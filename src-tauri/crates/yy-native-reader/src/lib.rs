use std::ffi::OsStr;
use std::time::Duration;

use serde_json::Value;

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

pub struct NativeReader {
    enabled: bool,
    inner: Option<drive::Supervisor>,
}

impl NativeReader {
    pub fn off() -> Self {
        Self {
            enabled: false,
            inner: None,
        }
    }

    pub fn failed() -> Self {
        Self {
            enabled: true,
            inner: None,
        }
    }

    pub fn spawn_sibling() -> Result<Self, ReaderError> {
        #[cfg(target_os = "macos")]
        {
            let inner = drive::spawn_sibling()?;
            Ok(Self {
                enabled: true,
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
        if !self.enabled {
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
        if self.inner.is_some() {
            let _ = self.publish(None);
        }
    }

    pub fn shutdown(&self) {
        if let Some(inner) = &self.inner {
            inner.shutdown();
        }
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
    let inner = drive::start_attached_timeout(inbound, outbound, ack_timeout).expect("pipe thread");
    NativeReader {
        enabled: true,
        inner: Some(inner),
    }
}

#[cfg(test)]
mod tests;
