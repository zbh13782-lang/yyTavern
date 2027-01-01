use serde::Serialize;
use serde_json::{Map, Value};

use crate::model::{Projection, Row, Target, positive};

pub(crate) const CAPABILITIES: [&str; 3] = ["openExtensions", "send", "stop"];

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
    OpenExtensions {
        handle: String,
        epoch: u64,
        revision: u64,
    },
    Send {
        handle: String,
        epoch: u64,
        revision: u64,
        client_request_id: String,
        text: String,
    },
    Stop {
        handle: String,
        epoch: u64,
        revision: u64,
        generation: u64,
    },
}

pub(crate) fn parse_incoming(text: &str, version: u64) -> Result<Incoming, ()> {
    let value: Value = serde_json::from_str(text).map_err(|_| ())?;
    let Some(map) = value.as_object() else {
        return Err(());
    };
    let frame_version = map.get("v").ok_or(())?;
    if positive(frame_version).map_err(|_| ())? != version {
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
        "openExtensions" if version == 2 => parse_open_extensions(map),
        "send" if version == 2 => parse_send(map),
        "stop" if version == 2 => parse_stop(map),
        "ready" | "snapshot" | "end" | "result" => Err(()),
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

fn parse_open_extensions(map: &Map<String, Value>) -> Result<Incoming, ()> {
    if map.len() != 5 {
        return Err(());
    }
    Ok(Incoming::OpenExtensions {
        handle: required_handle(map)?,
        epoch: required_positive(map, "epoch")?,
        revision: required_positive(map, "revision")?,
    })
}

fn parse_send(map: &Map<String, Value>) -> Result<Incoming, ()> {
    if map.len() != 7 {
        return Err(());
    }
    let client_request_id = map
        .get("clientRequestId")
        .and_then(Value::as_str)
        .ok_or(())?
        .to_owned();
    if !valid_request_id(&client_request_id) {
        return Err(());
    }
    let text = map
        .get("text")
        .and_then(Value::as_str)
        .ok_or(())?
        .to_owned();
    Ok(Incoming::Send {
        handle: required_handle(map)?,
        epoch: required_positive(map, "epoch")?,
        revision: required_positive(map, "revision")?,
        client_request_id,
        text,
    })
}

fn parse_stop(map: &Map<String, Value>) -> Result<Incoming, ()> {
    if map.len() != 6 {
        return Err(());
    }
    Ok(Incoming::Stop {
        handle: required_handle(map)?,
        epoch: required_positive(map, "epoch")?,
        revision: required_positive(map, "revision")?,
        generation: required_positive(map, "generation")?,
    })
}

pub(crate) fn valid_request_id(text: &str) -> bool {
    if text.is_empty() || text.len() > 64 {
        return false;
    }
    text.bytes()
        .all(|byte| byte.is_ascii_alphanumeric() || byte == b'-' || byte == b'_')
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

pub(crate) fn ready_frame(version: u64) -> Vec<u8> {
    if version == 2 {
        let frame = ReadyV2 {
            v: 2,
            kind: "ready",
            capabilities: CAPABILITIES,
        };
        encode(&frame)
    } else {
        line(br#"{"v":1,"type":"ready"}"#)
    }
}

pub(crate) fn snapshot_frame(
    version: u64,
    handle: &str,
    epoch: u64,
    revision: u64,
    seq: u64,
    projection: &Projection,
) -> Vec<u8> {
    let frame = SnapshotLine {
        v: version,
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

pub(crate) fn end_frame(version: u64, handle: &str, epoch: u64, seq: u64, reason: &str) -> Vec<u8> {
    let frame = EndLine {
        v: version,
        kind: "end",
        handle,
        epoch,
        seq,
        reason,
    };
    encode(&frame)
}

pub(crate) fn send_result(
    client_request_id: &str,
    accepted: Option<u64>,
    reason: Option<&str>,
) -> Vec<u8> {
    let mut map = Map::new();
    map.insert("v".to_owned(), Value::from(2));
    map.insert("type".to_owned(), Value::from("result"));
    map.insert("action".to_owned(), Value::from("send"));
    map.insert(
        "clientRequestId".to_owned(),
        Value::from(client_request_id.to_owned()),
    );
    if let Some(generation) = accepted {
        map.insert("status".to_owned(), Value::from("accepted"));
        map.insert("generation".to_owned(), Value::from(generation));
    } else {
        map.insert("status".to_owned(), Value::from("rejected"));
        map.insert(
            "reason".to_owned(),
            Value::from(reason.unwrap_or("unavailable")),
        );
    }
    encode(&Value::Object(map))
}

pub(crate) fn open_result(accepted: bool, reason: Option<&str>) -> Vec<u8> {
    let mut map = Map::new();
    map.insert("v".to_owned(), Value::from(2));
    map.insert("type".to_owned(), Value::from("result"));
    map.insert("action".to_owned(), Value::from("openExtensions"));
    if accepted {
        map.insert("status".to_owned(), Value::from("accepted"));
    } else {
        map.insert("status".to_owned(), Value::from("rejected"));
        map.insert(
            "reason".to_owned(),
            Value::from(reason.unwrap_or("unavailable")),
        );
    }
    encode(&Value::Object(map))
}

pub(crate) fn stop_result(generation: u64, accepted: bool, reason: Option<&str>) -> Vec<u8> {
    let mut map = Map::new();
    map.insert("v".to_owned(), Value::from(2));
    map.insert("type".to_owned(), Value::from("result"));
    map.insert("action".to_owned(), Value::from("stop"));
    map.insert("generation".to_owned(), Value::from(generation));
    if accepted {
        map.insert("status".to_owned(), Value::from("accepted"));
    } else {
        map.insert("status".to_owned(), Value::from("rejected"));
        map.insert(
            "reason".to_owned(),
            Value::from(reason.unwrap_or("unavailable")),
        );
    }
    encode(&Value::Object(map))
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
struct ReadyV2 {
    v: u64,
    #[serde(rename = "type")]
    kind: &'static str,
    capabilities: [&'static str; 3],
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
