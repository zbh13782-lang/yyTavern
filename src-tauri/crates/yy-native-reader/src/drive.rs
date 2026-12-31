use std::collections::VecDeque;
use std::fs::File;
use std::io::{self, Read, Write};
use std::os::fd::{AsRawFd, FromRawFd, IntoRawFd};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;
use std::time::Duration;

use crate::model::{MAX_LINE, Projection, ReaderError};
use crate::session::Session;

const WAKE_TIMEOUT: Duration = Duration::from_millis(500);

pub(crate) struct Supervisor {
    shared: Arc<Shared>,
    stopped: AtomicBool,
    done: Mutex<Receiver<()>>,
    pid: Option<i32>,
    _join: Option<JoinHandle<()>>,
}

struct Shared {
    closed: AtomicBool,
    queue: Mutex<VecDeque<Control>>,
    wake: Mutex<File>,
}

enum Control {
    Publish(Option<Projection>, Sender<Result<(), ReaderError>>),
    Shutdown,
}

pub(crate) fn sibling_program(current_exe: &Path) -> Result<PathBuf, ReaderError> {
    let Some(parent) = current_exe.parent() else {
        return Err(ReaderError::Spawn);
    };
    if parent.as_os_str().is_empty() {
        return Err(ReaderError::Spawn);
    }
    Ok(parent.join("yyTavern"))
}

pub(crate) fn stdio_command(program: &Path) -> Command {
    let mut command = Command::new(program);
    command.arg("--tt-stdio");
    command
}

#[cfg(target_os = "macos")]
pub(crate) fn spawn_sibling() -> Result<Supervisor, ReaderError> {
    let current_exe = std::env::current_exe().map_err(|_| ReaderError::Spawn)?;
    let program = sibling_program(&current_exe)?;
    let mut command = stdio_command(&program);
    command
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::inherit());
    let child = command.spawn().map_err(|_| ReaderError::Spawn)?;
    let mut reap = Reap(Some(child));
    let child = reap.0.as_mut().ok_or(ReaderError::Spawn)?;
    let stdout = child.stdout.take().ok_or(ReaderError::Spawn)?;
    let stdin = child.stdin.take().ok_or(ReaderError::Spawn)?;
    let inbound = unsafe { File::from_raw_fd(stdout.into_raw_fd()) };
    let outbound = unsafe { File::from_raw_fd(stdin.into_raw_fd()) };
    let pid = i32::try_from(child.id()).ok().filter(|pid| *pid > 0);
    start(Some(inbound), outbound, reap.0.take(), pid)
}

#[cfg(test)]
pub(crate) fn start_attached(
    inbound: impl IntoRawFd,
    outbound: impl IntoRawFd,
) -> Result<Supervisor, ReaderError> {
    let inbound = unsafe { File::from_raw_fd(inbound.into_raw_fd()) };
    let outbound = unsafe { File::from_raw_fd(outbound.into_raw_fd()) };
    start(Some(inbound), outbound, None, None)
}

struct Reap(Option<Child>);

impl Drop for Reap {
    fn drop(&mut self) {
        if let Some(mut child) = self.0.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
    }
}

fn start(
    inbound: Option<File>,
    outbound: File,
    child: Option<Child>,
    pid: Option<i32>,
) -> Result<Supervisor, ReaderError> {
    let mut reap = Reap(child);
    let (wake_read, wake_write) = io::pipe().map_err(|_| ReaderError::Spawn)?;
    let wake_read = unsafe { File::from_raw_fd(wake_read.into_raw_fd()) };
    let wake_write = unsafe { File::from_raw_fd(wake_write.into_raw_fd()) };
    for file in [&wake_read, &wake_write, &outbound] {
        set_nonblocking(file).map_err(|_| ReaderError::Spawn)?;
    }
    if let Some(inbound) = &inbound {
        set_nonblocking(inbound).map_err(|_| ReaderError::Spawn)?;
    }
    let shared = Arc::new(Shared {
        closed: AtomicBool::new(false),
        queue: Mutex::new(VecDeque::new()),
        wake: Mutex::new(wake_write),
    });
    let (done_tx, done_rx) = mpsc::channel();
    let io = Io {
        inbound,
        outbound: Some(outbound),
        out_buf: Vec::new(),
        wake: wake_read,
        line: Vec::new(),
        session: Session::new(),
        shared: Arc::clone(&shared),
        child: reap.0.take(),
        dead: false,
        stop: false,
    };
    let join = std::thread::Builder::new()
        .name("yy-native-reader".to_owned())
        .spawn(move || thread_main(io, done_tx))
        .map_err(|_| ReaderError::Spawn)?;
    Ok(Supervisor {
        shared,
        stopped: AtomicBool::new(false),
        done: Mutex::new(done_rx),
        pid,
        _join: Some(join),
    })
}

impl Supervisor {
    pub(crate) fn request(&self, projection: Option<Projection>) -> Result<(), ReaderError> {
        let (sender, receiver) = mpsc::channel();
        self.enqueue(Control::Publish(projection, sender))?;
        receiver.recv().unwrap_or(Err(ReaderError::Closed))
    }

    pub(crate) fn shutdown(&self) {
        if self.stopped.swap(true, Ordering::AcqRel) {
            return;
        }
        let _ = &self._join;
        let _ = self.enqueue(Control::Shutdown);
        let _ = lock(&self.done).recv_timeout(WAKE_TIMEOUT);
        if let Some(pid) = self.pid {
            unsafe {
                libc::kill(pid, libc::SIGKILL);
            }
        }
    }

    fn enqueue(&self, control: Control) -> Result<(), ReaderError> {
        {
            let mut queue = lock(&self.shared.queue);
            let closed = self.shared.closed.load(Ordering::Acquire);
            if closed && !matches!(control, Control::Shutdown) {
                return Err(ReaderError::Closed);
            }
            queue.push_back(control);
        }
        let mut wake = lock(&self.shared.wake);
        let _ = wake.write(&[1]);
        Ok(())
    }
}

fn thread_main(mut io: Io, done: Sender<()>) {
    let _done = Done(done);
    io.run();
}

struct Done(Sender<()>);

impl Drop for Done {
    fn drop(&mut self) {
        let _ = self.0.send(());
    }
}

struct Io {
    inbound: Option<File>,
    outbound: Option<File>,
    out_buf: Vec<u8>,
    wake: File,
    line: Vec<u8>,
    session: Session,
    shared: Arc<Shared>,
    child: Option<Child>,
    dead: bool,
    stop: bool,
}

impl Drop for Io {
    fn drop(&mut self) {
        self.close_connection();
    }
}

struct Ready {
    inbound: bool,
    outbound: bool,
    wake: bool,
}

impl Io {
    fn run(&mut self) {
        let mut inbound_ready = false;
        while !self.stop {
            if inbound_ready {
                self.read_inbound();
            }
            if self.drain_controls() {
                break;
            }
            let ready = self.poll_once();
            if ready.outbound && self.flush().is_err() {
                self.fail("io");
            }
            inbound_ready = ready.inbound;
            if ready.wake {
                self.drain_wake();
            }
        }
    }

    fn drain_controls(&mut self) -> bool {
        let batch: Vec<Control> = {
            let mut queue = lock(&self.shared.queue);
            queue.drain(..).collect()
        };
        for control in batch {
            if self.stop {
                if let Control::Publish(_, reply) = control {
                    let _ = reply.send(Err(ReaderError::Closed));
                }
                continue;
            }
            match control {
                Control::Shutdown => {
                    self.shutdown_child();
                    return true;
                }
                Control::Publish(projection, reply) => self.publish(projection, reply),
            }
        }
        self.stop
    }

    fn publish(&mut self, projection: Option<Projection>, reply: Sender<Result<(), ReaderError>>) {
        if self.dead {
            let _ = reply.send(Err(ReaderError::Closed));
            return;
        }
        match self.session.accept(projection) {
            Err(error) => {
                let _ = reply.send(Err(error));
            }
            Ok(effect) => {
                for frame in effect.frames {
                    self.out_buf.extend(frame);
                }
                let broken = self.flush().is_err();
                if let Some(reason) = effect.close {
                    let _ = reply.send(Err(ReaderError::Closed));
                    self.fail(reason);
                } else if broken {
                    let _ = reply.send(Err(ReaderError::Closed));
                    self.fail("io");
                } else {
                    let _ = reply.send(Ok(()));
                }
            }
        }
    }

    fn shutdown_child(&mut self) {
        if !self.dead
            && let Some(frame) = self.session.shutdown_end()
        {
            self.out_buf.extend(frame);
            let _ = self.flush();
        }
        self.stop = true;
        self.close_connection();
    }

    fn read_inbound(&mut self) {
        let mut buf = [0u8; 8192];
        loop {
            let step = {
                let Some(file) = self.inbound.as_mut() else {
                    return;
                };
                match file.read(&mut buf) {
                    Ok(0) => Step::Eof,
                    Ok(n) => Step::Bytes(n),
                    Err(error) if error.kind() == io::ErrorKind::Interrupted => Step::Retry,
                    Err(error) if error.kind() == io::ErrorKind::WouldBlock => Step::Block,
                    Err(_) => Step::Error,
                }
            };
            match step {
                Step::Retry => continue,
                Step::Block => return,
                Step::Eof => {
                    let reason = if self.line.is_empty() {
                        "eof"
                    } else {
                        "incomplete line"
                    };
                    self.fail(reason);
                    return;
                }
                Step::Error => {
                    self.fail("io");
                    return;
                }
                Step::Bytes(n) => {
                    if self.consume(&buf[..n]) {
                        return;
                    }
                }
            }
        }
    }

    fn consume(&mut self, bytes: &[u8]) -> bool {
        self.line.extend_from_slice(bytes);
        loop {
            let Some(pos) = self.line.iter().position(|byte| *byte == b'\n') else {
                if self.line.len() > MAX_LINE - 1 {
                    self.fail("line too long");
                    return true;
                }
                return false;
            };
            if pos + 1 > MAX_LINE {
                self.fail("line too long");
                return true;
            }
            let mut raw: Vec<u8> = self.line.drain(..=pos).collect();
            raw.pop();
            let text = match std::str::from_utf8(&raw) {
                Ok(text) => text.to_owned(),
                Err(_) => {
                    self.fail("bad utf-8");
                    return true;
                }
            };
            let effect = self.session.feed(&text);
            for frame in effect.frames {
                self.out_buf.extend(frame);
            }
            if self.flush().is_err() {
                self.fail("io");
                return true;
            }
            if let Some(reason) = effect.close {
                self.fail(reason);
                return true;
            }
        }
    }

    fn flush(&mut self) -> Result<(), ()> {
        let Some(mut file) = self.outbound.take() else {
            return Err(());
        };
        let result = loop {
            if self.out_buf.is_empty() {
                break Ok(());
            }
            match file.write(&self.out_buf) {
                Ok(0) => break Err(()),
                Ok(n) => {
                    self.out_buf.drain(..n);
                }
                Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                Err(error) if error.kind() == io::ErrorKind::WouldBlock => break Ok(()),
                Err(_) => break Err(()),
            }
        };
        if result.is_ok() {
            self.outbound = Some(file);
        }
        result
    }

    fn poll_once(&mut self) -> Ready {
        let mut fds = [libc::pollfd {
            fd: -1,
            events: 0,
            revents: 0,
        }; 3];
        let mut count = 0usize;
        let mut inbound_at = None;
        let mut outbound_at = None;
        if let Some(file) = self.inbound.as_ref() {
            fds[count] = libc::pollfd {
                fd: file.as_raw_fd(),
                events: libc::POLLIN,
                revents: 0,
            };
            inbound_at = Some(count);
            count += 1;
        }
        if !self.out_buf.is_empty()
            && let Some(file) = self.outbound.as_ref()
        {
            fds[count] = libc::pollfd {
                fd: file.as_raw_fd(),
                events: libc::POLLOUT,
                revents: 0,
            };
            outbound_at = Some(count);
            count += 1;
        }
        fds[count] = libc::pollfd {
            fd: self.wake.as_raw_fd(),
            events: libc::POLLIN,
            revents: 0,
        };
        let wake_at = count;
        count += 1;
        let ready = loop {
            let rc = unsafe { libc::poll(fds.as_mut_ptr(), count as libc::nfds_t, -1) };
            if rc < 0 {
                let error = io::Error::last_os_error();
                if error.kind() == io::ErrorKind::Interrupted {
                    continue;
                }
                self.fail("io");
                self.stop = true;
                return Ready {
                    inbound: false,
                    outbound: false,
                    wake: false,
                };
            }
            break rc;
        };
        if ready == 0 {
            return Ready {
                inbound: false,
                outbound: false,
                wake: false,
            };
        }
        if flagged(&fds, wake_at, libc::POLLNVAL) {
            self.fail("io");
            self.stop = true;
        }
        Ready {
            inbound: inbound_at.is_some_and(|index| {
                flagged(&fds, index, libc::POLLIN | libc::POLLHUP | libc::POLLERR)
            }),
            outbound: outbound_at.is_some_and(|index| {
                flagged(&fds, index, libc::POLLOUT | libc::POLLERR | libc::POLLHUP)
            }),
            wake: flagged(&fds, wake_at, libc::POLLIN | libc::POLLHUP | libc::POLLERR),
        }
    }

    fn drain_wake(&mut self) {
        let mut buf = [0u8; 64];
        loop {
            match self.wake.read(&mut buf) {
                Ok(0) => return,
                Ok(_) => continue,
                Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                Err(_) => return,
            }
        }
    }

    fn fail(&mut self, reason: &'static str) {
        if self.dead {
            return;
        }
        tracing::error!(
            target: "tauritavern::user_error",
            reason,
            "yy native reader connection closed"
        );
        self.close_connection();
    }

    fn close_connection(&mut self) {
        if self.dead {
            return;
        }
        self.dead = true;
        self.session.mark_closed();
        {
            let mut queue = lock(&self.shared.queue);
            self.shared.closed.store(true, Ordering::Release);
            for control in queue.drain(..) {
                if let Control::Publish(_, reply) = control {
                    let _ = reply.send(Err(ReaderError::Closed));
                }
            }
        }
        self.inbound = None;
        self.outbound = None;
        self.out_buf.clear();
        self.line.clear();
        self.kill_child();
    }

    fn kill_child(&mut self) {
        if let Some(mut child) = self.child.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
    }
}

enum Step {
    Bytes(usize),
    Eof,
    Retry,
    Block,
    Error,
}

fn flagged(fds: &[libc::pollfd], index: usize, mask: i16) -> bool {
    fds[index].revents & mask != 0
}

fn set_nonblocking(file: &File) -> io::Result<()> {
    let fd = file.as_raw_fd();
    let flags = unsafe { libc::fcntl(fd, libc::F_GETFL) };
    if flags < 0 {
        return Err(io::Error::last_os_error());
    }
    let rc = unsafe { libc::fcntl(fd, libc::F_SETFL, flags | libc::O_NONBLOCK) };
    if rc < 0 {
        return Err(io::Error::last_os_error());
    }
    Ok(())
}

fn lock<T>(mutex: &Mutex<T>) -> std::sync::MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(|poison| poison.into_inner())
}
