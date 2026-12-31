use std::collections::HashSet;
use std::path::Path;

use serde_json::Value;

use tt_domain::errors::DomainError;
use tt_ports::repositories::chat_types::{
    ChatMessageReadItem, ChatMessageRole, ChatMessagesReadResult,
};

use super::payload_reader::{OpenedChatFile, Records, io_error};
use super::{FileChatRepository, classify_message_role};
use crate::chat_jsonl::{parse_header_integrity, parse_record};

enum Selection {
    Original(HashSet<usize>),
    Transcript,
}

impl FileChatRepository {
    pub(super) async fn read_character_chat_messages_internal(
        &self,
        character_name: &str,
        file_name: &str,
        indices: &[usize],
    ) -> Result<ChatMessagesReadResult, DomainError> {
        let path = self
            .resolve_character_chat_path(character_name, file_name)
            .await?;
        read_chat_messages_from_path(
            &path,
            Selection::Original(indices.iter().copied().collect()),
        )
        .await
    }

    pub(super) async fn read_group_chat_messages_internal(
        &self,
        chat_id: &str,
        indices: &[usize],
    ) -> Result<ChatMessagesReadResult, DomainError> {
        let path = self.get_group_chat_path(chat_id)?;
        read_chat_messages_from_path(
            &path,
            Selection::Original(indices.iter().copied().collect()),
        )
        .await
    }

    pub async fn read_transcript(path: &Path) -> Result<ChatMessagesReadResult, DomainError> {
        read_chat_messages_from_path(path, Selection::Transcript).await
    }
}

async fn read_chat_messages_from_path(
    path: &Path,
    selection: Selection,
) -> Result<ChatMessagesReadResult, DomainError> {
    let source = OpenedChatFile::open(path).await?;
    let path = path.to_owned();
    tokio::task::spawn_blocking(move || {
        let mut records = Records::new(source.full_range());
        let mut buffer = Vec::new();
        if records.next(&mut buffer).map_err(io_error)?.is_some() {
            parse_header_integrity(&buffer)?;
        }
        let mut messages = Vec::new();
        let mut index = 0;
        while records.next(&mut buffer).map_err(io_error)?.is_some() {
            let value = parse_record(&buffer).map_err(|error| {
                DomainError::InvalidData(format!(
                    "Invalid chat message {index} in {}: {error}",
                    path.display()
                ))
            })?;
            match &selection {
                Selection::Original(ids) if !ids.contains(&index) => {}
                Selection::Original(_) => messages.push(read_item_from_value(index, &value, None)?),
                Selection::Transcript => {
                    let display = value
                        .get("extra")
                        .and_then(|extra| extra.get("display_text"))
                        .and_then(Value::as_str)
                        .filter(|text| !text.is_empty());
                    messages.push(read_item_from_value(index, &value, display)?);
                }
            }
            index += 1;
        }
        source.check_unchanged().map_err(io_error)?;
        Ok(ChatMessagesReadResult {
            total_messages: index,
            messages,
        })
    })
    .await
    .map_err(|error| DomainError::InternalError(format!("Reading chat messages: {error}")))?
}

fn read_item_from_value(
    index: usize,
    value: &Value,
    display: Option<&str>,
) -> Result<ChatMessageReadItem, DomainError> {
    let text = value.get("mes").and_then(Value::as_str).ok_or_else(|| {
        DomainError::InvalidData(format!("Chat message {index} has no string `mes` field"))
    })?;
    let name = value
        .get("name")
        .and_then(Value::as_str)
        .map(ToString::to_string);
    let send_date = value
        .get("send_date")
        .and_then(Value::as_str)
        .map(ToString::to_string);

    Ok(ChatMessageReadItem {
        index,
        role: role_from_message_value(value),
        name,
        send_date,
        text: display.unwrap_or(text).to_owned(),
    })
}

fn role_from_message_value(value: &Value) -> ChatMessageRole {
    let role = value.get("role").and_then(Value::as_str);
    let is_user = value
        .get("is_user")
        .and_then(Value::as_bool)
        .unwrap_or(false);
    let is_system = value
        .get("is_system")
        .and_then(Value::as_bool)
        .unwrap_or(false);

    classify_message_role(role, is_user, is_system)
}
