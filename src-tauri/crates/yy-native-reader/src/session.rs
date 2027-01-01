use std::collections::{HashSet, VecDeque};
use serde_json::{Map, Value};

use crate::PageSink;

use crate::frame::{self, Incoming};
use crate::model::{Epochs, Kind, MAX_SAFE, Projection, ReaderError, Target, bump};

const RECENT_SEND_LIMIT: usize = 64;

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
    revision: u64,
    target: Target,
    last_seq: u64,
    inflight: Option<u64>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Reason {
    Identity,
    Duplicate,
    Command,
    Generation,
    Unavailable,
}

impl Reason {
    fn as_str(self) -> &'static str {
        match self {
            Self::Identity => "identity",
            Self::Duplicate => "duplicate",
            Self::Command => "command",
            Self::Generation => "generation",
            Self::Unavailable => "unavailable",
        }
    }

    fn parse(text: &str) -> Option<Self> {
        match text {
            "identity" => Some(Self::Identity),
            "duplicate" => Some(Self::Duplicate),
            "command" => Some(Self::Command),
            "generation" => Some(Self::Generation),
            "unavailable" => Some(Self::Unavailable),
            _ => None,
        }
    }
}

#[derive(Debug, Clone)]
enum SendOutcome {
    Accepted(u64),
    Rejected(Reason),
}

#[derive(Debug, Clone)]
struct SendRecord {
    id: String,
    handle: String,
    epoch: u64,
    outcome: SendOutcome,
}

enum ActionKind {
    OpenExtensions,
    Send {
        client_request_id: String,
        text: String,
    },
    Stop {
        generation: u64,
    },
}

struct PageAction {
    action_id: String,
    handle: String,
    epoch: u64,
    revision: u64,
    target: Target,
    kind: ActionKind,
    presented: bool,
}

pub(crate) struct Session {
    version: u64,
    phase: Phase,
    epochs: Epochs,
    next_epoch: u64,
    next_handle: u64,
    ended: HashSet<String>,
    held: Option<Projection>,
    pending: Option<Projection>,
    written: u64,
    acked: u64,
    binding: Option<PageSink>,
    bound_once: bool,
    next_action: u64,
    actions: Vec<PageAction>,
    high_water: u64,
    recent: VecDeque<SendRecord>,
    accepted_generation: Option<u64>,
    stopped_generation: Option<u64>,
}

impl Session {
    pub(crate) fn new(version: u64) -> Self {
        Self {
            version,
            phase: Phase::WaitHello,
            epochs: Epochs::new(),
            next_epoch: 1,
            next_handle: 1,
            ended: HashSet::new(),
            held: None,
            pending: None,
            written: 0,
            acked: 0,
            binding: None,
            bound_once: false,
            next_action: 1,
            actions: Vec::new(),
            high_water: 0,
            recent: VecDeque::new(),
            accepted_generation: None,
            stopped_generation: None,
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

    pub(crate) fn leave(&mut self) -> Effect {
        let mut effect = Effect::ok();
        if self.version == 2 {
            self.binding = None;
        }
        self.end_subscription("changed", &mut effect);
        effect
    }

    pub(crate) fn feed(&mut self, text: &str) -> Effect {
        if matches!(self.phase, Phase::Closed) {
            return Effect::close("closed");
        }
        let mut effect = Effect::ok();
        match frame::parse_incoming(text, self.version) {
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
        self.drop_actions();
        self.phase = Phase::Closed;
        self.held = None;
        self.pending = None;
        self.binding = None;
    }

    pub(crate) fn v2_bind(&mut self, sink: PageSink) -> bool {
        if self.version != 2 || self.bound_once || matches!(self.phase, Phase::Closed) {
            return false;
        }
        self.bound_once = true;
        self.binding = Some(sink);
        true
    }

    pub(crate) fn v2_check_present(&self, action_id: &str) -> bool {
        if self.version != 2 || self.binding.is_none() {
            return false;
        }
        let Some(action) = self.find_action(action_id) else {
            return false;
        };
        if action.presented || !matches!(action.kind, ActionKind::OpenExtensions) {
            return false;
        }
        self.action_matches_acked_snapshot(action)
    }

    pub(crate) fn v2_confirm_present(&mut self, action_id: &str) -> bool {
        if self.version != 2 || self.binding.is_none() {
            return false;
        }
        let Some(index) = self.actions.iter().position(|action| action.action_id == action_id) else {
            return false;
        };
        let valid = {
            let action = &self.actions[index];
            !action.presented
                && matches!(action.kind, ActionKind::OpenExtensions)
                && self.action_matches_acked_snapshot(action)
        };
        if !valid {
            return false;
        }
        self.actions[index].presented = true;
        true
    }

    pub(crate) fn v2_page_result(&mut self, result: Value) -> Effect {
        let mut effect = Effect::ok();
        if self.version != 2 || self.binding.is_none() {
            return effect;
        }
        let Some(map) = result.as_object() else {
            return effect;
        };
        let Some(action_id) = map.get("actionId").and_then(Value::as_str) else {
            return effect;
        };
        if !frame::valid_request_id(action_id) {
            return effect;
        }
        let Some(index) = self.actions.iter().position(|action| action.action_id == action_id) else {
            return effect;
        };
        if !self.action_still_valid(index) {
            let action = self.actions.remove(index);
            self.record_dropped_action(&action);
            return effect;
        }
        let action = self.actions.remove(index);
        self.complete_action(action, map, &mut effect);
        effect
    }

    fn dispatch(&mut self, incoming: Incoming, effect: &mut Effect) {
        match incoming {
            Incoming::Hello => self.hello(effect),
            Incoming::Subscribe => self.subscribe(effect),
            Incoming::Ack { handle, epoch, seq } => self.ack(handle, epoch, seq, effect),
            Incoming::Cancel { handle, epoch } => self.cancel(handle, epoch, effect),
            Incoming::OpenExtensions {
                handle,
                epoch,
                revision,
            } => self.v2_open_extensions(handle, epoch, revision, effect),
            Incoming::Send {
                handle,
                epoch,
                revision,
                client_request_id,
                text,
            } => self.v2_send(
                handle,
                epoch,
                revision,
                client_request_id,
                text,
                effect,
            ),
            Incoming::Stop {
                handle,
                epoch,
                revision,
                generation,
            } => self.v2_stop(handle, epoch, revision, generation, effect),
        }
    }

    fn hello(&mut self, effect: &mut Effect) {
        if !matches!(self.phase, Phase::WaitHello) {
            effect.close = Some("illegal frame");
            return;
        }
        effect.frames.push(frame::ready_frame(self.version));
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
        } else {
            self.drop_actions();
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
        let frame = frame::end_frame(self.version, &handle, epoch, seq, reason);
        self.ended.insert(handle);
        self.pending = None;
        self.phase = Phase::WaitSubscribe;
        self.drop_actions();
        self.accepted_generation = None;
        self.stopped_generation = None;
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
        let bytes = frame::snapshot_frame(
            self.version,
            &handle,
            epoch,
            revision,
            seq,
            &projection,
        );
        self.written += 1;
        self.phase = Phase::Subscribed {
            live: Some(Live {
                handle,
                epoch,
                revision,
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

    fn live_handle_epoch(&self, handle: &str, epoch: u64) -> bool {
        matches!(
            &self.phase,
            Phase::Subscribed { live: Some(live) } if live.handle == handle && live.epoch == epoch
        )
    }

    fn acked_live(&self) -> Option<&Live> {
        match &self.phase {
            Phase::Subscribed { live: Some(live) } if live.inflight.is_none() => Some(live),
            _ => None,
        }
    }

    fn action_matches_acked_snapshot(&self, action: &PageAction) -> bool {
        let Some(live) = self.acked_live() else {
            return false;
        };
        live.handle == action.handle
            && live.epoch == action.epoch
            && live.revision == action.revision
            && live.target == action.target
    }

    fn action_still_valid(&self, index: usize) -> bool {
        let Some(action) = self.actions.get(index) else {
            return false;
        };
        matches!(
            &self.phase,
            Phase::Subscribed { live: Some(live) }
                if live.handle == action.handle
                    && live.epoch == action.epoch
                    && live.target == action.target
        )
    }

    fn find_action(&self, action_id: &str) -> Option<&PageAction> {
        self.actions
            .iter()
            .find(|action| action.action_id == action_id)
    }

    fn find_send_action(&self, client_request_id: &str) -> Option<&PageAction> {
        self.actions.iter().find(|action| {
            matches!(
                &action.kind,
                ActionKind::Send {
                    client_request_id: id,
                    ..
                } if id == client_request_id
            )
        })
    }

    fn find_send_action_any(&self) -> Option<&PageAction> {
        self.actions
            .iter()
            .find(|action| matches!(action.kind, ActionKind::Send { .. }))
    }

    fn find_open_action(&self) -> Option<&PageAction> {
        self.actions
            .iter()
            .find(|action| matches!(action.kind, ActionKind::OpenExtensions))
    }

    fn find_stop_action(&self, handle: &str, epoch: u64, generation: u64) -> Option<&PageAction> {
        self.actions.iter().find(|action| {
            action.handle == handle
                && action.epoch == epoch
                && matches!(action.kind, ActionKind::Stop { generation: g } if g == generation)
        })
    }

    fn alloc_action_id(&mut self) -> Option<String> {
        if self.next_action >= MAX_SAFE {
            return None;
        }
        let id = format!("a-{}", self.next_action);
        self.next_action += 1;
        Some(id)
    }

    fn deliver_action(&self, action: &PageAction) -> bool {
        let Some(sink) = &self.binding else {
            return false;
        };
        let target = serde_json::to_value(&action.target).expect("target serializes");
        let mut payload = Map::new();
        payload.insert("actionId".to_owned(), Value::from(action.action_id.clone()));
        match &action.kind {
            ActionKind::OpenExtensions => {
                payload.insert("action".to_owned(), Value::from("openExtensions"));
                payload.insert("target".to_owned(), target);
            }
            ActionKind::Send {
                client_request_id: _,
                text,
            } => {
                payload.insert("action".to_owned(), Value::from("send"));
                payload.insert("target".to_owned(), target);
                payload.insert("text".to_owned(), Value::from(text.clone()));
            }
            ActionKind::Stop { generation } => {
                payload.insert("action".to_owned(), Value::from("stop"));
                payload.insert("target".to_owned(), target);
                payload.insert("generation".to_owned(), Value::from(*generation));
            }
        }
        sink(Value::Object(payload))
    }

    fn push_send_record(&mut self, record: SendRecord) {
        if self.recent.len() >= RECENT_SEND_LIMIT {
            self.recent.pop_front();
        }
        self.recent.push_back(record);
    }

    fn record_dropped_action(&mut self, action: &PageAction) {
        if let ActionKind::Send {
            client_request_id,
            ..
        } = &action.kind
        {
            self.push_send_record(SendRecord {
                id: client_request_id.clone(),
                handle: action.handle.clone(),
                epoch: action.epoch,
                outcome: SendOutcome::Rejected(Reason::Unavailable),
            });
        }
    }

    fn drop_actions(&mut self) {
        let actions = std::mem::take(&mut self.actions);
        for action in actions {
            self.record_dropped_action(&action);
        }
    }

    fn write_send_result(&self, effect: &mut Effect, id: &str, outcome: &SendOutcome) {
        match outcome {
            SendOutcome::Accepted(generation) => {
                effect.frames.push(frame::send_result(id, Some(*generation), None));
            }
            SendOutcome::Rejected(reason) => {
                effect
                    .frames
                    .push(frame::send_result(id, None, Some(reason.as_str())));
            }
        }
    }

    fn send_numeric(id: &str) -> Option<u64> {
        let digits = id.strip_prefix("req-")?;
        if digits.is_empty() || digits.starts_with('0') || !digits.bytes().all(|b| b.is_ascii_digit())
        {
            return None;
        }
        let number = digits.parse::<u64>().ok()?;
        if number == 0 || number > MAX_SAFE {
            return None;
        }
        Some(number)
    }

    fn v2_open_extensions(
        &mut self,
        handle: String,
        epoch: u64,
        revision: u64,
        effect: &mut Effect,
    ) {
        if self.ended.contains(&handle) {
            return;
        }
        if !matches!(self.phase, Phase::Subscribed { .. }) {
            effect.close = Some("illegal frame");
            return;
        }
        let identity_ok = self
            .acked_live()
            .is_some_and(|live| live.handle == handle && live.epoch == epoch && live.revision == revision);
        if !identity_ok {
            effect
                .frames
                .push(frame::open_result(false, Some(Reason::Identity.as_str())));
            return;
        }
        if self.find_open_action().is_some() {
            effect
                .frames
                .push(frame::open_result(false, Some(Reason::Unavailable.as_str())));
            return;
        }
        let Some(live) = self.acked_live().cloned() else {
            return;
        };
        let Some(action_id) = self.alloc_action_id() else {
            effect.close = Some("out of bounds");
            return;
        };
        let action = PageAction {
            action_id,
            handle,
            epoch,
            revision,
            target: live.target,
            kind: ActionKind::OpenExtensions,
            presented: false,
        };
        let delivered = self.deliver_action(&action);
        if !delivered {
            effect
                .frames
                .push(frame::open_result(false, Some(Reason::Unavailable.as_str())));
            return;
        }
        self.actions.push(action);
    }

    fn v2_send(
        &mut self,
        handle: String,
        epoch: u64,
        revision: u64,
        client_request_id: String,
        text: String,
        effect: &mut Effect,
    ) {
        if self.ended.contains(&handle) {
            return;
        }
        if !matches!(self.phase, Phase::Subscribed { .. }) {
            effect.close = Some("illegal frame");
            return;
        }
        if !self.live_handle_epoch(&handle, epoch) {
            effect.frames.push(frame::send_result(
                &client_request_id,
                None,
                Some(Reason::Identity.as_str()),
            ));
            return;
        }
        if self.find_send_action(&client_request_id).is_some() {
            return;
        }
        if let Some(record) = self
            .recent
            .iter()
            .find(|record| record.id == client_request_id)
            .cloned()
        {
            if record.handle == handle && record.epoch == epoch {
                self.write_send_result(effect, &client_request_id, &record.outcome);
            } else {
                effect.frames.push(frame::send_result(
                    &client_request_id,
                    None,
                    Some(Reason::Duplicate.as_str()),
                ));
            }
            return;
        }
        let Some(number) = Self::send_numeric(&client_request_id) else {
            effect.frames.push(frame::send_result(
                &client_request_id,
                None,
                Some(Reason::Unavailable.as_str()),
            ));
            return;
        };
        if number <= self.high_water {
            effect.frames.push(frame::send_result(
                &client_request_id,
                None,
                Some(Reason::Unavailable.as_str()),
            ));
            return;
        }
        self.high_water = number;
        let record = |handle: &str, epoch: u64, outcome: SendOutcome| SendRecord {
            id: client_request_id.clone(),
            handle: handle.to_owned(),
            epoch,
            outcome,
        };
        let acked = self
            .acked_live()
            .filter(|live| live.handle == handle && live.epoch == epoch && live.revision == revision)
            .cloned();
        let Some(live) = acked else {
            let outcome = SendOutcome::Rejected(Reason::Identity);
            self.push_send_record(record(&handle, epoch, outcome.clone()));
            self.write_send_result(effect, &client_request_id, &outcome);
            return;
        };
        let trimmed = text.trim();
        let pre_reason = if trimmed.is_empty() {
            Some(Reason::Unavailable)
        } else if trimmed.starts_with('/') {
            Some(Reason::Command)
        } else if live.target.kind == Kind::Group {
            Some(Reason::Unavailable)
        } else if self.find_send_action_any().is_some() {
            Some(Reason::Unavailable)
        } else {
            None
        };
        if let Some(reason) = pre_reason {
            let outcome = SendOutcome::Rejected(reason);
            self.push_send_record(record(&handle, epoch, outcome.clone()));
            self.write_send_result(effect, &client_request_id, &outcome);
            return;
        }
        let Some(action_id) = self.alloc_action_id() else {
            effect.close = Some("out of bounds");
            return;
        };
        let action = PageAction {
            action_id,
            handle: handle.clone(),
            epoch,
            revision,
            target: live.target,
            kind: ActionKind::Send {
                client_request_id: client_request_id.clone(),
                text,
            },
            presented: false,
        };
        let delivered = self.deliver_action(&action);
        if !delivered {
            let outcome = SendOutcome::Rejected(Reason::Unavailable);
            self.push_send_record(record(&handle, epoch, outcome.clone()));
            self.write_send_result(effect, &client_request_id, &outcome);
            return;
        }
        self.actions.push(action);
    }

    fn v2_stop(
        &mut self,
        handle: String,
        epoch: u64,
        revision: u64,
        generation: u64,
        effect: &mut Effect,
    ) {
        if self.ended.contains(&handle) {
            return;
        }
        if !matches!(self.phase, Phase::Subscribed { .. }) {
            effect.close = Some("illegal frame");
            return;
        }
        let reject = |effect: &mut Effect, reason: Reason| {
            effect.frames.push(frame::stop_result(
                generation,
                false,
                Some(reason.as_str()),
            ));
        };
        if !self.live_handle_epoch(&handle, epoch) {
            reject(effect, Reason::Identity);
            return;
        }
        let Some(live) = self.acked_live().cloned() else {
            reject(effect, Reason::Identity);
            return;
        };
        if live.target.kind == Kind::Group {
            reject(effect, Reason::Unavailable);
            return;
        }
        if let Some(last) = self.accepted_generation {
            if generation < last {
                reject(effect, Reason::Generation);
                return;
            }
            if generation == last {
                if self.find_stop_action(&handle, epoch, generation).is_some() {
                    return;
                }
                if self.stopped_generation == Some(generation) {
                    effect.frames.push(frame::stop_result(
                        generation,
                        true,
                        None,
                    ));
                    return;
                }
                if revision != live.revision {
                    reject(effect, Reason::Identity);
                    return;
                }
                self.forward_stop(live, handle, epoch, revision, generation, effect);
                return;
            }
            if revision != live.revision {
                reject(effect, Reason::Identity);
                return;
            }
            reject(effect, Reason::Unavailable);
            return;
        }
        if revision != live.revision {
            reject(effect, Reason::Identity);
            return;
        }
        reject(effect, Reason::Unavailable);
    }

    fn forward_stop(
        &mut self,
        live: Live,
        handle: String,
        epoch: u64,
        revision: u64,
        generation: u64,
        effect: &mut Effect,
    ) {
        let Some(action_id) = self.alloc_action_id() else {
            effect.close = Some("out of bounds");
            return;
        };
        let action = PageAction {
            action_id,
            handle,
            epoch,
            revision,
            target: live.target,
            kind: ActionKind::Stop { generation },
            presented: false,
        };
        let delivered = self.deliver_action(&action);
        if !delivered {
            effect.frames.push(frame::stop_result(
                generation,
                false,
                Some(Reason::Unavailable.as_str()),
            ));
            return;
        }
        self.actions.push(action);
    }

    fn complete_action(
        &mut self,
        action: PageAction,
        map: &Map<String, Value>,
        effect: &mut Effect,
    ) {
        match action.kind {
            ActionKind::OpenExtensions => {
                let accepted = exact_keys(map, &["actionId", "status"])
                    && map.get("status").and_then(Value::as_str) == Some("accepted");
                if accepted {
                    if action.presented {
                        effect.frames.push(frame::open_result(true, None));
                    } else {
                        effect.frames.push(frame::open_result(
                            false,
                            Some(Reason::Unavailable.as_str()),
                        ));
                    }
                    return;
                }
                if exact_keys(map, &["actionId", "status", "reason"])
                    && map.get("status").and_then(Value::as_str) == Some("rejected")
                    && let Some(reason) = map
                        .get("reason")
                        .and_then(Value::as_str)
                        .and_then(Reason::parse)
                {
                    effect
                        .frames
                        .push(frame::open_result(false, Some(reason.as_str())));
                    return;
                }
                effect.frames.push(frame::open_result(
                    false,
                    Some(Reason::Unavailable.as_str()),
                ));
            }
            ActionKind::Send {
                client_request_id,
                text: _,
            } => {
                let outcome = if exact_keys(map, &["actionId", "status", "generation"])
                    && map.get("status").and_then(Value::as_str) == Some("accepted")
                    && let Some(generation) = map
                        .get("generation")
                        .and_then(Value::as_u64)
                        .filter(|value| *value > 0 && *value <= MAX_SAFE)
                {
                    if self.accepted_generation != Some(generation) {
                        self.stopped_generation = None;
                    }
                    self.accepted_generation = Some(generation);
                    SendOutcome::Accepted(generation)
                } else if exact_keys(map, &["actionId", "status", "reason"])
                    && map.get("status").and_then(Value::as_str) == Some("rejected")
                    && let Some(reason) = map
                        .get("reason")
                        .and_then(Value::as_str)
                        .and_then(Reason::parse)
                {
                    SendOutcome::Rejected(reason)
                } else {
                    SendOutcome::Rejected(Reason::Unavailable)
                };
                self.push_send_record(SendRecord {
                    id: client_request_id.clone(),
                    handle: action.handle,
                    epoch: action.epoch,
                    outcome: outcome.clone(),
                });
                self.write_send_result(effect, &client_request_id, &outcome);
            }
            ActionKind::Stop { generation } => {
                let matches_generation = map
                    .get("generation")
                    .and_then(Value::as_u64)
                    .is_some_and(|value| value == generation);
                if exact_keys(map, &["actionId", "status", "generation"])
                    && map.get("status").and_then(Value::as_str) == Some("accepted")
                    && matches_generation
                {
                    if self.accepted_generation == Some(generation) {
                        self.stopped_generation = Some(generation);
                    }
                    effect
                        .frames
                        .push(frame::stop_result(generation, true, None));
                } else if exact_keys(map, &["actionId", "status", "generation", "reason"])
                    && map.get("status").and_then(Value::as_str) == Some("rejected")
                    && matches_generation
                    && let Some(reason) = map
                        .get("reason")
                        .and_then(Value::as_str)
                        .and_then(Reason::parse)
                {
                    effect.frames.push(frame::stop_result(
                        generation,
                        false,
                        Some(reason.as_str()),
                    ));
                } else {
                    effect.frames.push(frame::stop_result(
                        generation,
                        false,
                        Some(Reason::Unavailable.as_str()),
                    ));
                }
            }
        }
    }
}

fn exact_keys(map: &Map<String, Value>, keys: &[&str]) -> bool {
    map.len() == keys.len() && keys.iter().all(|key| map.contains_key(*key))
}
