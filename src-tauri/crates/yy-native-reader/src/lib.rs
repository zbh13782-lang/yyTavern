use std::ffi::OsStr;
use std::sync::Arc;
use std::time::Duration;

use serde_json::Value;

pub type PageSink = Arc<dyn Fn(Value) -> bool + Send + Sync>;

#[cfg(all(unix, any(target_os = "macos", test)))]
mod drive;
#[cfg(all(unix, any(target_os = "macos", test)))]
mod frame;
#[cfg(all(unix, any(target_os = "macos", test)))]
mod session;
#[cfg(not(all(unix, any(target_os = "macos", test))))]
mod drive {
    use std::time::Duration;

    use crate::model::{Projection, ReaderError};

    use serde_json::Value;

    use crate::PageSink;

    pub(crate) struct Supervisor;

    impl Supervisor {
        pub(crate) fn request(&self, _projection: Option<Projection>) -> Result<(), ReaderError> {
            Err(ReaderError::NotRunning)
        }

        pub(crate) fn wait_acked(
            &self,
            _count: u64,
            _timeout: Duration,
        ) -> Result<(), ReaderError> {
            Err(ReaderError::Unsupported)
        }

        pub(crate) fn leave(&self) {}

        pub(crate) fn v2_bind(&self, _sink: PageSink) -> bool {
            false
        }

        pub(crate) fn v2_check_present(&self, _action_id: String) -> bool {
            false
        }

        pub(crate) fn v2_confirm_present(&self, _action_id: String) -> bool {
            false
        }

        pub(crate) fn v2_result(&self, _result: Value) -> bool {
            false
        }

        pub(crate) fn shutdown(&self) {}
    }
}
mod model;

pub use model::{ReaderError, RejectReason};

use model::parse_projection;

pub fn flag_enabled<I, S>(args: I) -> bool
where
    I: IntoIterator<Item = S>,
    S: AsRef<OsStr>,
{
    args.into_iter()
        .any(|arg| arg.as_ref() == OsStr::new("--yy-native-reader"))
}

pub fn v2_flag_enabled<I, S>(args: I) -> bool
where
    I: IntoIterator<Item = S>,
    S: AsRef<OsStr>,
{
    args.into_iter()
        .any(|arg| arg.as_ref() == OsStr::new("--yy-native-reader-v2"))
}

pub struct NativeReader {
    enabled: bool,
    version: Option<u64>,
    inner: Option<drive::Supervisor>,
}

impl NativeReader {
    pub fn off() -> Self {
        Self {
            enabled: false,
            version: None,
            inner: None,
        }
    }

    pub fn failed() -> Self {
        Self {
            enabled: true,
            version: Some(1),
            inner: None,
        }
    }

    pub fn failed_v2() -> Self {
        Self {
            enabled: false,
            version: Some(2),
            inner: None,
        }
    }

    pub fn spawn_sibling() -> Result<Self, ReaderError> {
        #[cfg(target_os = "macos")]
        {
            let inner = drive::spawn_sibling()?;
            Ok(Self {
                enabled: true,
                version: Some(1),
                inner: Some(inner),
            })
        }
        #[cfg(not(target_os = "macos"))]
        {
            Err(ReaderError::Unsupported)
        }
    }

    pub fn spawn_sibling_v2() -> Result<Self, ReaderError> {
        #[cfg(target_os = "macos")]
        {
            let inner = drive::spawn_sibling_v2()?;
            Ok(Self {
                enabled: false,
                version: Some(2),
                inner: Some(inner),
            })
        }
        #[cfg(not(target_os = "macos"))]
        {
            Err(ReaderError::Unsupported)
        }
    }

    pub fn enabled(&self) -> bool {
        self.enabled
    }

    pub fn publish(&self, projection: Option<Value>) -> Result<bool, ReaderError> {
        if self.version.is_none() {
            return Ok(false);
        }
        let projection = match projection {
            None => None,
            Some(projection) => Some(parse_projection(projection)?),
        };
        let Some(inner) = &self.inner else {
            return Err(ReaderError::NotRunning);
        };
        inner.request(projection)?;
        Ok(true)
    }

    pub fn leave(&self) {
        if let Some(inner) = &self.inner {
            inner.leave();
        }
    }

    pub fn shutdown(&self) {
        if let Some(inner) = &self.inner {
            inner.shutdown();
        }
    }

    pub fn v2_bind(&self, sink: PageSink) -> bool {
        if self.version != Some(2) {
            return false;
        }
        let Some(inner) = &self.inner else {
            return false;
        };
        inner.v2_bind(sink)
    }

    pub fn v2_check_present(&self, action_id: &str) -> bool {
        if self.version != Some(2) {
            return false;
        }
        let Some(inner) = &self.inner else {
            return false;
        };
        inner.v2_check_present(action_id.to_owned())
    }

    pub fn v2_confirm_present(&self, action_id: &str) -> bool {
        if self.version != Some(2) {
            return false;
        }
        let Some(inner) = &self.inner else {
            return false;
        };
        inner.v2_confirm_present(action_id.to_owned())
    }

    pub fn v2_result(&self, result: Value) -> bool {
        if self.version != Some(2) {
            return false;
        }
        let Some(inner) = &self.inner else {
            return false;
        };
        inner.v2_result(result)
    }

    pub(crate) fn wait_for_acks(&self, count: u64, timeout: Duration) -> Result<(), ReaderError> {
        let Some(inner) = &self.inner else {
            return Err(ReaderError::NotRunning);
        };
        inner.wait_acked(count, timeout)
    }
}

pub fn accept_sibling_snapshot() -> Result<(), ReaderError> {
    let reader = NativeReader::spawn_sibling()?;
    accept_one(&reader, Some(synthetic("合成")))?;
    reader.wait_for_acks(1, Duration::from_secs(12))?;
    accept_one(&reader, None)?;
    accept_one(&reader, Some(synthetic("下一份")))?;
    reader.wait_for_acks(2, Duration::from_secs(12))?;
    Ok(())
}

fn accept_one(reader: &NativeReader, projection: Option<Value>) -> Result<(), ReaderError> {
    if reader.publish(projection)? {
        Ok(())
    } else {
        Err(ReaderError::NotRunning)
    }
}

fn synthetic(text: &str) -> Value {
    serde_json::json!({
        "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
        "total": 1,
        "rows": [{
            "index": 0,
            "author": "甲",
            "text": text,
            "role": "user",
            "rich": false
        }]
    })
}

impl Drop for NativeReader {
    fn drop(&mut self) {
        self.shutdown();
    }
}

#[cfg(all(test, unix))]
fn attach_with_timeout(
    inbound: impl std::os::fd::IntoRawFd,
    outbound: impl std::os::fd::IntoRawFd,
    ack_timeout: Duration,
) -> NativeReader {
    attach_with_timeout_version(inbound, outbound, 1, ack_timeout)
}

#[cfg(all(test, unix))]
fn attach_with_timeout_version(
    inbound: impl std::os::fd::IntoRawFd,
    outbound: impl std::os::fd::IntoRawFd,
    version: u64,
    ack_timeout: Duration,
) -> NativeReader {
    let inner = drive::start_attached_version(inbound, outbound, version, ack_timeout)
        .expect("pipe thread");
    NativeReader {
        enabled: version == 1,
        version: Some(version),
        inner: Some(inner),
    }
}

#[cfg(test)]
mod tests;
