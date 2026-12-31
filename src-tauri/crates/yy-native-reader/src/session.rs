use std::collections::HashSet;

use crate::frame::{self, Incoming};
use crate::model::{Epochs, MAX_SAFE, Projection, ReaderError, Target, bump};

#[derive(Debug)]
pub(crate) struct Effect {
    pub(crate) frames: Vec<Vec<u8>>,
    pub(crate) close: Option<&'static str>,
}

impl Effect {
    fn ok() -> Self {
        Self {
            frames: Vec::new(),
            close: None,
        }
    }

    fn close(reason: &'static str) -> Self {
        Self {
            frames: Vec::new(),
            close: Some(reason),
        }
    }
}

#[derive(Debug)]
enum Phase {
    WaitHello,
    WaitSubscribe,
    Subscribed { live: Option<Live> },
    Closed,
}

#[derive(Debug, Clone)]
struct Live {
    handle: String,
    epoch: u64,
    target: Target,
    last_seq: u64,
    inflight: Option<u64>,
}

#[derive(Debug)]
pub(crate) struct Session {
    phase: Phase,
    epochs: Epochs,
    next_epoch: u64,
    next_handle: u64,
    ended: HashSet<String>,
    held: Option<Projection>,
    pending: Option<Projection>,
    written: u64,
    acked: u64,
}

impl Session {
    pub(crate) fn new() -> Self {
        Self {
            phase: Phase::WaitHello,
            epochs: Epochs::new(),
            next_epoch: 1,
            next_handle: 1,
            ended: HashSet::new(),
            held: None,
            pending: None,
            written: 0,
            acked: 0,
        }
    }

    pub(crate) fn inflight_seq(&self) -> Option<u64> {
        match &self.phase {
            Phase::Subscribed { live: Some(live) } => live.inflight,
            _ => None,
        }
    }

    pub(crate) fn counts(&self) -> (u64, u64) {
        (self.written, self.acked)
    }

    pub(crate) fn accept(&mut self, projection: Option<Projection>) -> Result<Effect, ReaderError> {
        if matches!(self.phase, Phase::Closed) {
            return Err(ReaderError::Closed);
        }
        let mut effect = Effect::ok();
        match projection {
            None => self.end_subscription("changed", &mut effect),
            Some(projection) => self.project(projection, &mut effect),
        }
        Ok(effect)
    }

    pub(crate) fn feed(&mut self, text: &str) -> Effect {
        if matches!(self.phase, Phase::Closed) {
            return Effect::close("closed");
        }
        let mut effect = Effect::ok();
        match frame::parse_incoming(text) {
            Ok(incoming) => self.dispatch(incoming, &mut effect),
            Err(()) => effect.close = Some("illegal frame"),
        }
        effect
    }

    pub(crate) fn shutdown_end(&mut self) -> Option<Vec<u8>> {
        let mut effect = Effect::ok();
        self.end_subscription("closed", &mut effect);
        effect.frames.pop()
    }

    pub(crate) fn mark_closed(&mut self) {
        self.phase = Phase::Closed;
        self.held = None;
        self.pending = None;
    }

    fn dispatch(&mut self, incoming: Incoming, effect: &mut Effect) {
        match incoming {
            Incoming::Hello => self.hello(effect),
            Incoming::Subscribe => self.subscribe(effect),
            Incoming::Ack { handle, epoch, seq } => self.ack(handle, epoch, seq, effect),
            Incoming::Cancel { handle, epoch } => self.cancel(handle, epoch, effect),
        }
    }

    fn hello(&mut self, effect: &mut Effect) {
        if !matches!(self.phase, Phase::WaitHello) {
            effect.close = Some("illegal frame");
            return;
        }
        effect.frames.push(frame::ready_frame());
        self.phase = Phase::WaitSubscribe;
    }

    fn subscribe(&mut self, effect: &mut Effect) {
        if !matches!(self.phase, Phase::WaitSubscribe) {
            effect.close = Some("illegal frame");
            return;
        }
        self.phase = Phase::Subscribed { live: None };
        if let Some(projection) = self.held.take() {
            self.write_snapshot(projection, effect);
        }
    }

    fn project(&mut self, projection: Projection, effect: &mut Effect) {
        let same_inflight = match &self.phase {
            Phase::Subscribed { live: Some(live) } => {
                live.target == projection.target && live.inflight.is_some()
            }
            _ => false,
        };
        let different = match &self.phase {
            Phase::Subscribed { live: Some(live) } => live.target != projection.target,
            _ => false,
        };
        if same_inflight {
            self.pending = Some(projection);
            return;
        }
        if different {
            self.end("changed", effect);
            self.held = Some(projection);
            return;
        }
        match &self.phase {
            Phase::WaitHello | Phase::WaitSubscribe => self.held = Some(projection),
            Phase::Subscribed { .. } => self.write_snapshot(projection, effect),
            Phase::Closed => {}
        }
    }

    fn end_subscription(&mut self, reason: &str, effect: &mut Effect) {
        self.held = None;
        self.pending = None;
        if matches!(self.phase, Phase::Subscribed { live: Some(_) }) {
            self.end(reason, effect);
        }
    }

    fn ack(&mut self, handle: String, epoch: u64, seq: u64, effect: &mut Effect) {
        if self.ended.contains(&handle) {
            return;
        }
        let matches = match &self.phase {
            Phase::Subscribed { live: Some(live) } => {
                live.handle == handle && live.epoch == epoch && live.inflight == Some(seq)
            }
            _ => false,
        };
        if !matches {
            effect.close = Some("illegal frame");
            return;
        }
        self.acked += 1;
        if let Phase::Subscribed { live: Some(live) } = &mut self.phase {
            live.inflight = None;
        }
        if let Some(pending) = self.pending.take() {
            self.write_snapshot(pending, effect);
        }
    }

    fn cancel(&mut self, handle: String, epoch: u64, effect: &mut Effect) {
        if self.ended.contains(&handle) {
            return;
        }
        let matches = match &self.phase {
            Phase::Subscribed { live: Some(live) } => live.handle == handle && live.epoch == epoch,
            _ => false,
        };
        if !matches {
            effect.close = Some("illegal frame");
            return;
        }
        self.held = None;
        self.end("cancelled", effect);
    }

    fn end(&mut self, reason: &str, effect: &mut Effect) {
        let Phase::Subscribed { live: Some(live) } = &self.phase else {
            return;
        };
        let Some(seq) = bump(live.last_seq) else {
            effect.close = Some("out of bounds");
            return;
        };
        let handle = live.handle.clone();
        let epoch = live.epoch;
        let frame = frame::end_frame(&handle, epoch, seq, reason);
        self.ended.insert(handle);
        self.pending = None;
        self.phase = Phase::WaitSubscribe;
        effect.frames.push(frame);
    }

    fn write_snapshot(&mut self, projection: Projection, effect: &mut Effect) {
        let Some((epoch, revision)) = self.allocate_revision(&projection.target) else {
            effect.close = Some("out of bounds");
            return;
        };
        let (handle, seq) = match &self.phase {
            Phase::Subscribed { live: None } => {
                let Some(seq) = bump(0) else {
                    effect.close = Some("out of bounds");
                    return;
                };
                (self.alloc_handle(), seq)
            }
            Phase::Subscribed { live: Some(live) } => {
                let Some(seq) = bump(live.last_seq) else {
                    effect.close = Some("out of bounds");
                    return;
                };
                (live.handle.clone(), seq)
            }
            _ => {
                effect.close = Some("illegal frame");
                return;
            }
        };
        if seq > MAX_SAFE || revision > MAX_SAFE || epoch > MAX_SAFE {
            effect.close = Some("out of bounds");
            return;
        }
        let bytes = frame::snapshot_frame(&handle, epoch, revision, seq, &projection);
        self.written += 1;
        self.phase = Phase::Subscribed {
            live: Some(Live {
                handle,
                epoch,
                target: projection.target,
                last_seq: seq,
                inflight: Some(seq),
            }),
        };
        effect.frames.push(bytes);
    }

    fn allocate_revision(&mut self, target: &Target) -> Option<(u64, u64)> {
        if let Some(slot) = self.epochs.get_mut(target) {
            let revision = bump(slot.revision)?;
            slot.revision = revision;
            return Some((slot.epoch, revision));
        }
        if self.next_epoch == 0 || self.next_epoch > MAX_SAFE {
            return None;
        }
        let epoch = self.next_epoch;
        self.next_epoch += 1;
        self.epochs.insert(
            target.clone(),
            crate::model::EpochSlot { epoch, revision: 1 },
        );
        Some((epoch, 1))
    }

    fn alloc_handle(&mut self) -> String {
        let handle = format!("h-{}", self.next_handle);
        self.next_handle += 1;
        handle
    }
}
