use std::ffi::OsStr;

use serde_json::Value;

#[cfg(all(unix, any(target_os = "macos", test)))]
mod drive;
mod frame;
mod model;
mod session;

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
}

impl Drop for NativeReader {
    fn drop(&mut self) {
        self.shutdown();
    }
}

#[cfg(all(test, unix))]
fn attach(
    inbound: impl std::os::fd::IntoRawFd,
    outbound: impl std::os::fd::IntoRawFd,
) -> NativeReader {
    let inner = drive::start_attached(inbound, outbound).expect("pipe thread");
    NativeReader {
        enabled: true,
        inner: Some(inner),
    }
}

#[cfg(test)]
mod tests;
