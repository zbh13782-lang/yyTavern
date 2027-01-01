use std::sync::Arc;

use serde_json::Value;
use tauri::{AppHandle, Manager, State, Webview, ipc::Channel};

use crate::presentation::commands::helpers::log_command;
use crate::presentation::errors::CommandError;
use crate::presentation::main_window_presenter::present_main_window_from_app;
use yy_native_reader::{NativeReader, PageSink, ReaderError};

pub fn install(app: &tauri::App) {
    let args: Vec<_> = std::env::args_os().collect();
    let v1 = yy_native_reader::flag_enabled(&args);
    let v2 = yy_native_reader::v2_flag_enabled(&args);
    let reader = match (v1, v2) {
        (true, true) => NativeReader::failed(),
        (true, false) => match NativeReader::spawn_sibling() {
            Ok(reader) => reader,
            Err(error) => {
                tracing::error!(
                    target: "tauritavern::user_error",
                    error = %error,
                    "yy native reader failed to start"
                );
                NativeReader::failed()
            }
        },
        (false, true) => match NativeReader::spawn_sibling_v2() {
            Ok(reader) => reader,
            Err(error) => {
                tracing::error!(
                    target: "tauritavern::user_error",
                    error = %error,
                    "yy native reader v2 failed to start"
                );
                NativeReader::failed_v2()
            }
        },
        (false, false) => NativeReader::off(),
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

#[tauri::command]
pub fn yy_v2_bind(
    webview: Webview,
    to_page: Channel<Value>,
    reader: State<'_, Arc<NativeReader>>,
) -> bool {
    log_command("yy_v2_bind");
    if webview.label() != "main" {
        return false;
    }
    let sink: PageSink = Arc::new(move |payload| to_page.send(payload).is_ok());
    reader.v2_bind(sink)
}

#[tauri::command]
pub fn yy_v2_present(
    webview: Webview,
    app: AppHandle,
    action_id: String,
    reader: State<'_, Arc<NativeReader>>,
) -> bool {
    log_command("yy_v2_present");
    if webview.label() != "main" || !reader.v2_check_present(&action_id) {
        return false;
    }
    if present_main_window_from_app(&app).is_err() {
        return false;
    }
    reader.v2_confirm_present(&action_id)
}

#[tauri::command]
pub async fn yy_v2_result(
    webview: Webview,
    result: Value,
    reader: State<'_, Arc<NativeReader>>,
) -> Result<bool, CommandError> {
    log_command("yy_v2_result");
    if webview.label() != "main" {
        return Ok(false);
    }
    let reader = reader.inner().clone();
    tauri::async_runtime::spawn_blocking(move || reader.v2_result(result))
        .await
        .map_err(|error| CommandError::InternalServerError(error.to_string()))
}
