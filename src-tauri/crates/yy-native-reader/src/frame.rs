use serde::Serialize;
use serde_json::{Map, Value};

use crate::model::{Projection, Row, Target, positive};

#[derive(Debug)]
pub(crate) enum Incoming {
    Hello,
    Subscribe,
    Ack {
        handle: String,
        epoch: u64,
        seq: u64,
    },
    Cancel {
        handle: String,
        epoch: u64,
    },
}

pub(crate) fn parse_incoming(text: &str) -> Result<Incoming, ()> {
    let value: Value = serde_json::from_str(text).map_err(|_| ())?;
    let Some(map) = value.as_object() else {
        return Err(());
    };
    let version = map.get("v").ok_or(())?;
    if positive(version).map_err(|_| ())? != 1 {
        return Err(());
    }
    let Some(kind) = map.get("type").and_then(Value::as_str) else {
        return Err(());
    };
    match kind {
        "hello" | "subscribe" => {
            if map.len() != 2 {
                return Err(());
            }
            if kind == "hello" {
                Ok(Incoming::Hello)
            } else {
                Ok(Incoming::Subscribe)
            }
        }
        "ack" => parse_ack(map),
        "cancel" => parse_cancel(map),
        "ready" | "snapshot" | "end" => Err(()),
        _ => Err(()),
    }
}

fn parse_ack(map: &Map<String, Value>) -> Result<Incoming, ()> {
    if map.len() != 5 {
        return Err(());
    }
    Ok(Incoming::Ack {
        handle: required_handle(map)?,
        epoch: required_positive(map, "epoch")?,
        seq: required_positive(map, "seq")?,
    })
}

fn parse_cancel(map: &Map<String, Value>) -> Result<Incoming, ()> {
    if map.len() != 4 {
        return Err(());
    }
    Ok(Incoming::Cancel {
        handle: required_handle(map)?,
        epoch: required_positive(map, "epoch")?,
    })
}

fn required_handle(map: &Map<String, Value>) -> Result<String, ()> {
    let Some(handle) = map.get("handle").and_then(Value::as_str) else {
        return Err(());
    };
    if handle.is_empty() {
        return Err(());
    }
    Ok(handle.to_owned())
}

fn required_positive(map: &Map<String, Value>, key: &str) -> Result<u64, ()> {
    let value = map.get(key).ok_or(())?;
    positive(value).map_err(|_| ())
}

pub(crate) fn ready_frame() -> Vec<u8> {
    line(br#"{"v":1,"type":"ready"}"#)
}

pub(crate) fn snapshot_frame(
    handle: &str,
    epoch: u64,
    revision: u64,
    seq: u64,
    projection: &Projection,
) -> Vec<u8> {
    let frame = SnapshotLine {
        v: 1,
        kind: "snapshot",
        handle,
        epoch,
        revision,
        seq,
        target: &projection.target,
        total: projection.total,
        rows: &projection.rows,
    };
    encode(&frame)
}

pub(crate) fn end_frame(handle: &str, epoch: u64, seq: u64, reason: &str) -> Vec<u8> {
    let frame = EndLine {
        v: 1,
        kind: "end",
        handle,
        epoch,
        seq,
        reason,
    };
    encode(&frame)
}

fn encode<T: Serialize>(value: &T) -> Vec<u8> {
    let mut bytes = serde_json::to_vec(value).expect("frame types serialize");
    bytes.push(b'\n');
    bytes
}

fn line(bytes: &[u8]) -> Vec<u8> {
    let mut line = bytes.to_vec();
    line.push(b'\n');
    line
}

#[derive(Serialize)]
struct SnapshotLine<'a> {
    v: u64,
    #[serde(rename = "type")]
    kind: &'static str,
    handle: &'a str,
    epoch: u64,
    revision: u64,
    seq: u64,
    target: &'a Target,
    total: u64,
    rows: &'a [Row],
}

#[derive(Serialize)]
struct EndLine<'a> {
    v: u64,
    #[serde(rename = "type")]
    kind: &'static str,
    handle: &'a str,
    epoch: u64,
    seq: u64,
    reason: &'a str,
}
