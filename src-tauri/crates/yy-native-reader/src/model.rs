#![cfg_attr(not(all(unix, any(target_os = "macos", test))), allow(dead_code))]

use std::collections::HashMap;

use serde::Serialize;
use serde_json::{Map, Value};
use thiserror::Error;

pub(crate) const MAX_SAFE: u64 = 9_007_199_254_740_991;
pub(crate) const MAX_LINE: usize = 8_388_608;
pub(crate) const MAX_ROWS: u64 = 50;

#[derive(Debug, Error, PartialEq, Eq)]
pub enum ReaderError {
    #[error("native reader is not running")]
    NotRunning,
    #[error("native reader is only available on macOS")]
    Unsupported,
    #[error("yyTavern sibling could not be started")]
    Spawn,
    #[error("native reader connection closed")]
    Closed,
    #[error("snapshot was not acknowledged")]
    AckTimeout,
    #[error("projection rejected: {0}")]
    Rejected(RejectReason),
}

#[derive(Debug, Error, PartialEq, Eq)]
pub enum RejectReason {
    #[error("undeclared field")]
    UndeclaredField,
    #[error("missing field")]
    MissingField,
    #[error("bad type")]
    BadType,
    #[error("out of bounds")]
    OutOfBounds,
    #[error("bad enum")]
    BadEnum,
    #[error("path in target")]
    Path,
    #[error("empty target")]
    Empty,
    #[error("row length")]
    RowLength,
    #[error("index")]
    Index,
}

#[derive(Debug, Clone, PartialEq, Eq, Hash, Serialize)]
pub(crate) struct Target {
    pub(crate) kind: Kind,
    pub(crate) id: String,
    #[serde(rename = "chatId")]
    pub(crate) chat_id: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize)]
#[serde(rename_all = "lowercase")]
pub(crate) enum Kind {
    Character,
    Group,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub(crate) struct Row {
    pub(crate) index: u64,
    pub(crate) author: String,
    pub(crate) text: String,
    pub(crate) role: Role,
    pub(crate) rich: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub(crate) enum Role {
    User,
    Assistant,
    System,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub(crate) struct Projection {
    pub(crate) target: Target,
    pub(crate) total: u64,
    pub(crate) rows: Vec<Row>,
}

pub(crate) fn parse_projection(value: Value) -> Result<Projection, ReaderError> {
    parse_projection_inner(value).map_err(ReaderError::Rejected)
}

fn parse_projection_inner(value: Value) -> Result<Projection, RejectReason> {
    let map = object(value)?;
    exact_keys(&map, &["target", "total", "rows"])?;
    let target = parse_target(
        map.get("target")
            .cloned()
            .ok_or(RejectReason::MissingField)?,
    )?;
    let total = non_negative(map.get("total").ok_or(RejectReason::MissingField)?)?;
    let rows_value = map.get("rows").ok_or(RejectReason::MissingField)?;
    let Value::Array(rows_value) = rows_value else {
        return Err(RejectReason::BadType);
    };
    let expected = std::cmp::min(total, MAX_ROWS) as usize;
    if rows_value.len() != expected {
        return Err(RejectReason::RowLength);
    }
    let start = total - expected as u64;
    let mut rows = Vec::with_capacity(expected);
    for (offset, row) in rows_value.iter().cloned().enumerate() {
        let row = parse_row(row)?;
        if row.index != start + offset as u64 {
            return Err(RejectReason::Index);
        }
        rows.push(row);
    }
    Ok(Projection {
        target,
        total,
        rows,
    })
}

fn parse_target(value: Value) -> Result<Target, RejectReason> {
    let map = object(value)?;
    exact_keys(&map, &["kind", "id", "chatId"])?;
    let kind = match map.get("kind").and_then(Value::as_str) {
        Some("character") => Kind::Character,
        Some("group") => Kind::Group,
        Some(_) => return Err(RejectReason::BadEnum),
        None => return Err(RejectReason::BadType),
    };
    let id = required_name(map.get("id").ok_or(RejectReason::MissingField)?)?;
    let chat_id = required_name(map.get("chatId").ok_or(RejectReason::MissingField)?)?;
    Ok(Target { kind, id, chat_id })
}

fn parse_row(value: Value) -> Result<Row, RejectReason> {
    let map = object(value)?;
    exact_keys(&map, &["index", "author", "text", "role", "rich"])?;
    let index = non_negative(map.get("index").ok_or(RejectReason::MissingField)?)?;
    let author = required_string(map.get("author").ok_or(RejectReason::MissingField)?)?;
    let text = required_string(map.get("text").ok_or(RejectReason::MissingField)?)?;
    let role = match map.get("role").and_then(Value::as_str) {
        Some("user") => Role::User,
        Some("assistant") => Role::Assistant,
        Some("system") => Role::System,
        Some(_) => return Err(RejectReason::BadEnum),
        None => return Err(RejectReason::BadType),
    };
    let Some(rich) = map.get("rich").and_then(Value::as_bool) else {
        return Err(RejectReason::BadType);
    };
    Ok(Row {
        index,
        author,
        text,
        role,
        rich,
    })
}

fn object(value: Value) -> Result<Map<String, Value>, RejectReason> {
    match value {
        Value::Object(map) => Ok(map),
        _ => Err(RejectReason::BadType),
    }
}

fn exact_keys(map: &Map<String, Value>, keys: &[&str]) -> Result<(), RejectReason> {
    for key in map.keys() {
        if !keys.contains(&key.as_str()) {
            return Err(RejectReason::UndeclaredField);
        }
    }
    for key in keys {
        if !map.contains_key(*key) {
            return Err(RejectReason::MissingField);
        }
    }
    Ok(())
}

fn required_string(value: &Value) -> Result<String, RejectReason> {
    value
        .as_str()
        .map(str::to_owned)
        .ok_or(RejectReason::BadType)
}

fn required_name(value: &Value) -> Result<String, RejectReason> {
    let text = required_string(value)?;
    if text.is_empty() {
        return Err(RejectReason::Empty);
    }
    if path_like(&text) {
        return Err(RejectReason::Path);
    }
    Ok(text)
}

fn path_like(text: &str) -> bool {
    if text.contains('/') || text.contains('\\') || text.starts_with('~') {
        return true;
    }
    let mut chars = text.chars();
    matches!(
        (chars.next(), chars.next()),
        (Some(letter), Some(':')) if letter.is_ascii_alphabetic()
    )
}

pub(crate) fn non_negative(value: &Value) -> Result<u64, RejectReason> {
    let Some(number) = value.as_number() else {
        return Err(RejectReason::BadType);
    };
    if !number.is_u64() {
        return Err(RejectReason::OutOfBounds);
    }
    let Some(number) = number.as_u64() else {
        return Err(RejectReason::OutOfBounds);
    };
    if number > MAX_SAFE {
        return Err(RejectReason::OutOfBounds);
    }
    Ok(number)
}

pub(crate) fn positive(value: &Value) -> Result<u64, RejectReason> {
    let number = non_negative(value)?;
    if number == 0 {
        return Err(RejectReason::OutOfBounds);
    }
    Ok(number)
}

pub(crate) fn bump(value: u64) -> Option<u64> {
    if value >= MAX_SAFE {
        None
    } else {
        Some(value + 1)
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub(crate) struct EpochSlot {
    pub(crate) epoch: u64,
    pub(crate) revision: u64,
}

pub(crate) type Epochs = HashMap<Target, EpochSlot>;
