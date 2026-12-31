use std::sync::Arc;

use tauri::{Manager, State};

use crate::presentation::commands::helpers::log_command;
use crate::presentation::errors::CommandError;
use yy_native_reader::{NativeReader, ReaderError};

pub fn install(app: &tauri::App) {
    let reader = if yy_native_reader::flag_enabled(std::env::args_os()) {
        match NativeReader::spawn_sibling() {
            Ok(reader) => reader,
            Err(error) => {
                tracing::error!(
                    target: "tauritavern::user_error",
                    error = %error,
                    "yy native reader failed to start"
                );
                NativeReader::failed()
            }
        }
    } else {
        NativeReader::off()
    };
    app.manage(Arc::new(reader));
}

pub fn on_main_page_started(webview: &tauri::Webview) {
    if let Some(reader) = webview.try_state::<Arc<NativeReader>>() {
        reader.leave();
    }
}

pub(crate) fn shutdown(app: &tauri::AppHandle) {
    if let Some(reader) = app.try_state::<Arc<NativeReader>>() {
        reader.shutdown();
    }
}

#[tauri::command]
pub fn yy_native_reader_enabled(reader: State<'_, Arc<NativeReader>>) -> bool {
    log_command("yy_native_reader_enabled");
    reader.enabled()
}

#[tauri::command]
pub async fn yy_publish_projection(
    reader: State<'_, Arc<NativeReader>>,
    projection: Option<serde_json::Value>,
) -> Result<bool, CommandError> {
    log_command("yy_publish_projection");
    let reader = reader.inner().clone();
    tauri::async_runtime::spawn_blocking(move || reader.publish(projection))
        .await
        .map_err(|error| CommandError::InternalServerError(error.to_string()))?
        .map_err(|error| match error {
            ReaderError::Rejected(reason) => CommandError::BadRequest(reason.to_string()),
            other => CommandError::InternalServerError(other.to_string()),
        })
}
