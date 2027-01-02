use std::ffi::OsStr;
use std::io::{Read, Write};
#[cfg(unix)]
use std::os::fd::AsRawFd;
use std::path::{Path, PathBuf};
#[cfg(unix)]
use std::sync::Arc;
use std::sync::mpsc;
#[cfg(unix)]
use std::time::Duration;

use serde_json::{Value, json};

use crate::model::{MAX_LINE, RejectReason};
use crate::{NativeReader, ReaderError, flag_enabled};

#[test]
fn flag_is_the_exact_argument() {
    assert!(flag_enabled(["--yy-native-reader"]));
    assert!(flag_enabled(["--yy-native-reader", "/tmp/not-a-program"]));
    assert!(!flag_enabled(std::iter::empty::<&str>()));
    assert!(!flag_enabled(["--yy-native-reader=1"]));
    assert!(!flag_enabled(["--yy-native-reader-extra"]));
}

#[test]
fn disabled_publish_does_not_start() {
    let reader = NativeReader::off();
    assert!(!reader.enabled());
    assert!(!reader.publish(None).unwrap());
    assert!(!reader.publish(Some(json!({ "extra": true }))).unwrap());
}

#[test]
fn failed_start_rejects_publish() {
    let reader = NativeReader::failed();
    assert!(reader.enabled());
    assert_eq!(reader.publish(None).unwrap_err(), ReaderError::NotRunning);
}

#[cfg(unix)]
#[test]
fn sibling_command_is_only_the_named_executable() {
    let program = crate::drive::sibling_program(Path::new(
        "/Applications/TauriTavern.app/Contents/MacOS/tauritavern",
    ))
    .unwrap();
    assert_eq!(
        program,
        PathBuf::from("/Applications/TauriTavern.app/Contents/MacOS/yyTavern")
    );
    let command = crate::drive::stdio_command(&program);
    assert_eq!(command.get_program(), program.as_os_str());
    let args: Vec<_> = command.get_args().collect();
    assert_eq!(args, [OsStr::new("--tt-stdio")]);
    assert!(crate::drive::sibling_program(Path::new("tauritavern")).is_err());
}

#[cfg(target_os = "macos")]
#[test]
fn missing_sibling_fails_without_a_fallback() {
    let current = std::env::current_exe().unwrap();
    let program = crate::drive::sibling_program(&current).unwrap();
    assert_eq!(program.file_name().unwrap(), "yyTavern");
    if program.exists() {
        return;
    }
    match NativeReader::spawn_sibling() {
        Err(ReaderError::Spawn) => {}
        Err(error) => panic!("unexpected error: {error}"),
        Ok(_) => panic!("sibling started"),
    }
}

#[cfg(unix)]
struct Peer {
    to_parent: Option<std::io::PipeWriter>,
    from_parent: std::io::PipeReader,
    pending: Vec<u8>,
}

#[cfg(unix)]
enum ReadLine {
    Line(Vec<u8>),
    Eof,
    Idle,
}

#[cfg(unix)]
fn pair() -> (NativeReader, Peer) {
    pair_with_timeout(crate::drive::ACK_TIMEOUT)
}

#[cfg(unix)]
fn pair_with_timeout(ack_timeout: Duration) -> (NativeReader, Peer) {
    let (parent_read, child_write) = std::io::pipe().unwrap();
    let (child_read, parent_write) = std::io::pipe().unwrap();
    let reader = crate::attach_with_timeout(parent_read, parent_write, ack_timeout);
    (
        reader,
        Peer {
            to_parent: Some(child_write),
            from_parent: child_read,
            pending: Vec::new(),
        },
    )
}

#[cfg(unix)]
impl Peer {
    fn send(&mut self, text: &str) {
        let mut line = text.as_bytes().to_vec();
        if !line.ends_with(b"\n") {
            line.push(b'\n');
        }
        self.to_parent.as_mut().unwrap().write_all(&line).unwrap();
    }

    fn send_raw(&mut self, bytes: &[u8]) {
        let _ = self.to_parent.as_mut().unwrap().write_all(bytes);
    }

    fn close_write(&mut self) {
        self.to_parent.take();
    }

    fn frame(&mut self) -> Value {
        match self.read_line(2_000) {
            ReadLine::Line(bytes) => serde_json::from_slice(&bytes).unwrap(),
            ReadLine::Eof => panic!("expected frame, connection closed"),
            ReadLine::Idle => panic!("expected frame, timed out"),
        }
    }

    fn assert_idle(&mut self) {
        match self.read_line(0) {
            ReadLine::Idle => {}
            ReadLine::Line(bytes) => {
                panic!("unexpected frame {}", String::from_utf8_lossy(&bytes))
            }
            ReadLine::Eof => panic!("unexpected eof"),
        }
    }

    fn assert_eof(&mut self) {
        match self.read_line(2_000) {
            ReadLine::Eof => {}
            ReadLine::Line(bytes) => {
                panic!("expected eof, got {}", String::from_utf8_lossy(&bytes))
            }
            ReadLine::Idle => panic!("expected eof, timed out"),
        }
    }

    fn drain_until_eof(&mut self) {
        loop {
            match self.read_line(2_000) {
                ReadLine::Line(_) => {}
                ReadLine::Eof => return,
                ReadLine::Idle => panic!("expected eof, timed out"),
            }
        }
    }

    fn read_line(&mut self, timeout_ms: i32) -> ReadLine {
        loop {
            if let Some(pos) = self.pending.iter().position(|byte| *byte == b'\n') {
                let mut line: Vec<u8> = self.pending.drain(..=pos).collect();
                line.pop();
                return ReadLine::Line(line);
            }
            let wait = if self.pending.is_empty() {
                timeout_ms
            } else {
                2_000
            };
            if !poll_in(self.from_parent.as_raw_fd(), wait) {
                return ReadLine::Idle;
            }
            let mut buf = [0u8; 4096];
            match self.from_parent.read(&mut buf) {
                Ok(0) => return ReadLine::Eof,
                Ok(n) => self.pending.extend_from_slice(&buf[..n]),
                Err(error) if error.kind() == std::io::ErrorKind::Interrupted => continue,
                Err(_) => return ReadLine::Eof,
            }
        }
    }
}

#[cfg(unix)]
fn poll_in(fd: std::os::fd::RawFd, timeout_ms: i32) -> bool {
    let mut fds = [libc::pollfd {
        fd,
        events: libc::POLLIN,
        revents: 0,
    }];
    loop {
        let rc = unsafe { libc::poll(fds.as_mut_ptr(), 1, timeout_ms) };
        if rc < 0 {
            let error = std::io::Error::last_os_error();
            if error.kind() == std::io::ErrorKind::Interrupted {
                continue;
            }
            return false;
        }
        return rc > 0;
    }
}

#[cfg(unix)]
fn row(index: u64, author: &str, text: &str, role: &str, rich: bool) -> Value {
    json!({
        "index": index,
        "author": author,
        "text": text,
        "role": role,
        "rich": rich
    })
}

#[cfg(unix)]
fn projection(kind: &str, id: &str, chat_id: &str, total: u64, rows: Vec<Value>) -> Value {
    json!({
        "target": { "kind": kind, "id": id, "chatId": chat_id },
        "total": total,
        "rows": rows
    })
}

#[cfg(unix)]
fn character(text: &str) -> Value {
    projection(
        "character",
        "角色甲",
        "聊天一",
        2,
        vec![
            row(0, "甲", "第一句", "user", false),
            row(1, "乙", text, "assistant", true),
        ],
    )
}

#[cfg(unix)]
fn handshake(reader: &NativeReader, peer: &mut Peer) {
    peer.send(r#"{"v":1,"type":"hello"}"#);
    assert_eq!(peer.frame()["type"], "ready");
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    assert!(reader.publish(None).unwrap());
    peer.assert_idle();
}

#[cfg(unix)]
fn ack(peer: &mut Peer, frame: &Value) {
    peer.send(
        &json!({
            "v": 1,
            "type": "ack",
            "handle": frame["handle"],
            "epoch": frame["epoch"],
            "seq": frame["seq"]
        })
        .to_string(),
    );
}

#[cfg(unix)]
#[test]
fn handshake_without_projection_writes_ready_only() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
}

#[cfg(unix)]
#[test]
fn projection_before_hello_is_held_until_subscribe() {
    let (reader, mut peer) = pair();
    assert!(reader.publish(Some(character("后写"))).unwrap());
    peer.assert_idle();
    peer.send(r#"{"v":1,"type":"hello"}"#);
    assert_eq!(peer.frame()["type"], "ready");
    peer.assert_idle();
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    let snapshot = peer.frame();
    assert_eq!(snapshot["type"], "snapshot");
    assert_eq!(snapshot["rows"][1]["text"], "后写");
}

#[cfg(unix)]
#[test]
fn snapshot_uses_parent_sequence_and_absolute_indexes() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    assert!(reader.publish(Some(character("带标记"))).unwrap());
    let snapshot = peer.frame();
    assert_eq!(snapshot["v"], 1);
    assert_eq!(snapshot["type"], "snapshot");
    assert_eq!(snapshot["handle"], "h-1");
    assert_eq!(snapshot["epoch"], 1);
    assert_eq!(snapshot["revision"], 1);
    assert_eq!(snapshot["seq"], 1);
    assert_eq!(snapshot["total"], 2);
    assert_eq!(snapshot["target"]["kind"], "character");
    assert_eq!(snapshot["target"]["id"], "角色甲");
    assert_eq!(snapshot["target"]["chatId"], "聊天一");
    assert_eq!(snapshot["rows"][0]["index"], 0);
    assert_eq!(snapshot["rows"][1]["index"], 1);
    assert_eq!(snapshot["rows"][1]["rich"], true);
    assert_eq!(snapshot["rows"][1]["text"], "带标记");
    ack(&mut peer, &snapshot);
}

#[cfg(unix)]
#[test]
fn empty_and_windowed_rows_follow_total() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    assert!(
        reader
            .publish(Some(projection("group", "分组甲", "聊天二", 0, vec![])))
            .unwrap()
    );
    let empty = peer.frame();
    assert_eq!(empty["total"], 0);
    assert_eq!(empty["rows"], json!([]));
    assert_eq!(empty["target"]["kind"], "group");
    ack(&mut peer, &empty);

    let rows: Vec<_> = (2..52)
        .map(|index| row(index, "甲", "句", "system", false))
        .collect();
    assert!(
        reader
            .publish(Some(projection("group", "分组甲", "聊天二", 52, rows)))
            .unwrap()
    );
    let window = peer.frame();
    assert_eq!(window["rows"].as_array().unwrap().len(), 50);
    assert_eq!(window["rows"][0]["index"], 2);
    assert_eq!(window["rows"][49]["index"], 51);
    assert_eq!(window["epoch"], empty["epoch"]);
    assert_eq!(window["revision"], 2);
    assert_eq!(window["seq"], 2);
    assert_eq!(window["handle"], empty["handle"]);
}

#[cfg(unix)]
#[test]
fn invalid_projection_does_not_write_or_close() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    let cases = [
        (
            projection("character", "a/b", "聊天一", 0, vec![]),
            RejectReason::Path,
        ),
        (
            projection("character", "~x", "聊天一", 0, vec![]),
            RejectReason::Path,
        ),
        (
            projection("character", "C:foo", "聊天一", 0, vec![]),
            RejectReason::Path,
        ),
        (
            projection("character", "角色甲", "a\\b", 0, vec![]),
            RejectReason::Path,
        ),
        (
            projection(
                "character",
                "角色甲",
                "聊天一",
                2,
                vec![row(0, "甲", "只一行", "user", false)],
            ),
            RejectReason::RowLength,
        ),
        (
            projection(
                "character",
                "角色甲",
                "聊天一",
                2,
                vec![
                    row(1, "甲", "错位", "user", false),
                    row(2, "乙", "错位", "assistant", false),
                ],
            ),
            RejectReason::Index,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
                "total": 0,
                "rows": [],
                "extra": true
            }),
            RejectReason::UndeclaredField,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一", "extra": 1 },
                "total": 0,
                "rows": []
            }),
            RejectReason::UndeclaredField,
        ),
        (
            projection(
                "character",
                "角色甲",
                "聊天一",
                1,
                vec![json!({
                    "index": 0,
                    "author": "甲",
                    "text": "句",
                    "role": "narrator",
                    "rich": false
                })],
            ),
            RejectReason::BadEnum,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
                "total": 1,
                "rows": [{
                    "index": 0,
                    "author": "甲",
                    "text": "句",
                    "role": "user",
                    "rich": false,
                    "extra": true
                }]
            }),
            RejectReason::UndeclaredField,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
                "total": 1.0,
                "rows": []
            }),
            RejectReason::OutOfBounds,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
                "total": 1.5,
                "rows": []
            }),
            RejectReason::OutOfBounds,
        ),
        (
            json!({
                "target": { "kind": "character", "id": "角色甲", "chatId": "聊天一" },
                "total": 1,
                "rows": [{
                    "index": 0.0,
                    "author": "甲",
                    "text": "句",
                    "role": "user",
                    "rich": false
                }]
            }),
            RejectReason::OutOfBounds,
        ),
    ];
    for (value, reason) in cases {
        assert_eq!(
            reader.publish(Some(value)).unwrap_err(),
            ReaderError::Rejected(reason)
        );
    }
    peer.assert_idle();
    assert!(reader.publish(Some(character("仍然可写"))).unwrap());
    assert_eq!(peer.frame()["rows"][1]["text"], "仍然可写");
}

#[cfg(unix)]
#[test]
fn same_target_updates_collapse_until_ack() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("一"))).unwrap();
    let first = peer.frame();
    reader.publish(Some(character("二"))).unwrap();
    reader.publish(Some(character("三"))).unwrap();
    peer.assert_idle();
    ack(&mut peer, &first);
    let second = peer.frame();
    assert_eq!(second["rows"][1]["text"], "三");
    assert_eq!(second["handle"], first["handle"]);
    assert_eq!(second["epoch"], first["epoch"]);
    assert_eq!(second["revision"], 2);
    assert_eq!(second["seq"], 2);
    peer.assert_idle();
}

#[cfg(unix)]
#[test]
fn null_before_a_handle_writes_nothing() {
    let (reader, mut peer) = pair();
    peer.send(r#"{"v":1,"type":"hello"}"#);
    assert_eq!(peer.frame()["type"], "ready");
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    assert!(reader.publish(None).unwrap());
    peer.assert_idle();
    assert!(reader.publish(Some(character("留下"))).unwrap());
    assert_eq!(peer.frame()["seq"], 1);
}

#[cfg(unix)]
#[test]
fn null_ends_changed_and_does_not_replay() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("旧"))).unwrap();
    let snapshot = peer.frame();
    reader.publish(Some(character("更新"))).unwrap();
    assert!(reader.publish(None).unwrap());
    let end = peer.frame();
    assert_eq!(end["type"], "end");
    assert_eq!(end["reason"], "changed");
    assert_eq!(end["handle"], snapshot["handle"]);
    assert_eq!(end["epoch"], snapshot["epoch"]);
    assert_eq!(end["seq"], 2);
    ack(&mut peer, &snapshot);
    assert!(reader.publish(Some(character("探针"))).unwrap());
    assert!(reader.publish(None).unwrap());
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    assert!(reader.publish(None).unwrap());
    peer.assert_idle();
    assert!(reader.publish(Some(character("新的"))).unwrap());
    let next = peer.frame();
    assert_eq!(next["handle"], "h-2");
    assert_eq!(next["seq"], 1);
    assert_eq!(next["epoch"], snapshot["epoch"]);
    assert_eq!(next["revision"], 2);
    assert_eq!(next["rows"][1]["text"], "新的");
}

#[cfg(unix)]
#[test]
fn target_change_keeps_epoch_on_the_same_target() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("角色"))).unwrap();
    let character_frame = peer.frame();
    reader
        .publish(Some(projection(
            "group",
            "分组甲",
            "聊天二",
            1,
            vec![row(0, "群", "系统", "system", false)],
        )))
        .unwrap();
    let changed = peer.frame();
    assert_eq!(changed["type"], "end");
    assert_eq!(changed["reason"], "changed");
    assert_eq!(changed["handle"], "h-1");
    assert_eq!(changed["seq"], 2);
    peer.assert_idle();
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    let group = peer.frame();
    assert_eq!(group["handle"], "h-2");
    assert_eq!(group["epoch"], 2);
    assert_eq!(group["revision"], 1);
    assert_eq!(group["seq"], 1);
    assert_eq!(group["target"]["kind"], "group");
    ack(&mut peer, &group);
    reader.publish(Some(character("回到角色"))).unwrap();
    let back_end = peer.frame();
    assert_eq!(back_end["reason"], "changed");
    assert_eq!(back_end["handle"], "h-2");
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    let again = peer.frame();
    assert_eq!(again["handle"], "h-3");
    assert_eq!(again["epoch"], character_frame["epoch"]);
    assert_eq!(again["revision"], 2);
    assert_eq!(again["seq"], 1);
    assert_eq!(again["rows"][1]["text"], "回到角色");
}

#[cfg(unix)]
#[test]
fn cancel_ignores_a_late_ack_and_accepts_the_next_subscribe() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("待取消"))).unwrap();
    let snapshot = peer.frame();
    peer.send(
        &json!({
            "v": 1,
            "type": "cancel",
            "handle": snapshot["handle"],
            "epoch": snapshot["epoch"]
        })
        .to_string(),
    );
    let end = peer.frame();
    assert_eq!(end["reason"], "cancelled");
    assert_eq!(end["seq"], 2);
    ack(&mut peer, &snapshot);
    peer.send(
        &json!({
            "v": 1,
            "type": "cancel",
            "handle": snapshot["handle"],
            "epoch": snapshot["epoch"]
        })
        .to_string(),
    );
    peer.send(r#"{"v":1,"type":"subscribe"}"#);
    assert!(reader.publish(None).unwrap());
    peer.assert_idle();
    assert!(reader.publish(Some(character("新的"))).unwrap());
    let next = peer.frame();
    assert_eq!(next["handle"], "h-2");
    assert_eq!(next["seq"], 1);
    assert_eq!(next["rows"][1]["text"], "新的");
}

#[cfg(unix)]
#[test]
fn shutdown_writes_closed_before_dropping_the_pipe() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("退出"))).unwrap();
    let snapshot = peer.frame();
    reader.shutdown();
    let end = peer.frame();
    assert_eq!(end["type"], "end");
    assert_eq!(end["reason"], "closed");
    assert_eq!(end["handle"], snapshot["handle"]);
    assert_eq!(end["seq"], 2);
}

#[cfg(unix)]
#[test]
fn illegal_frames_close_the_pipe() {
    expect_closed(|_reader, peer| peer.send(r#"{"v":1,"type":"nope"}"#));
    expect_closed(|_reader, peer| peer.send(r#"{"v":1,"type":"hello","extra":true}"#));
    expect_closed(|_reader, peer| {
        peer.send(r#"{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":1,"reason":"closed"}"#)
    });
    expect_closed(|_reader, peer| peer.send(r#"{"v":2,"type":"subscribe"}"#));
    expect_closed(|_reader, peer| peer.send_raw(&[0xff, b'\n']));
    expect_closed(|_reader, peer| {
        peer.send_raw(br#"{"v":1,"type":"subscribe""#);
        peer.close_write();
    });
    expect_closed(|reader, peer| {
        reader.publish(Some(character("在途"))).unwrap();
        let snapshot = peer.frame();
        peer.send(
            &json!({
                "v": 1,
                "type": "ack",
                "handle": snapshot["handle"],
                "epoch": snapshot["epoch"],
                "seq": 99
            })
            .to_string(),
        );
    });
    expect_closed(|_reader, peer| peer.send(r#"{"v":1,"type":"subscribe"}"#));
    expect_closed(|_reader, peer| {
        let mut bytes = vec![b'a'; MAX_LINE];
        bytes.push(b'\n');
        peer.send_raw(&bytes);
    });
}

#[cfg(unix)]
fn expect_closed(bad: impl FnOnce(&NativeReader, &mut Peer)) {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    bad(&reader, &mut peer);
    // 观察到父端关闭下行管道（EOF）后，入站非法帧已经完成处理，再断言后续发布被拒绝。
    peer.assert_eof();
    assert_eq!(
        reader.publish(Some(character("之后"))).unwrap_err(),
        ReaderError::Closed
    );
}

#[cfg(unix)]
#[test]
fn malformed_ack_after_end_still_closes() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("结束"))).unwrap();
    let snapshot = peer.frame();
    peer.send(
        &json!({
            "v": 1,
            "type": "cancel",
            "handle": snapshot["handle"],
            "epoch": snapshot["epoch"]
        })
        .to_string(),
    );
    assert_eq!(peer.frame()["reason"], "cancelled");
    peer.send(
        &json!({
            "v": 1,
            "type": "ack",
            "handle": snapshot["handle"],
            "epoch": snapshot["epoch"],
            "seq": snapshot["seq"],
            "extra": true
        })
        .to_string(),
    );
    peer.assert_eof();
    assert_eq!(
        reader.publish(Some(character("不再"))).unwrap_err(),
        ReaderError::Closed
    );
}

#[cfg(unix)]
#[test]
fn reader_drop_does_not_stick() {
    let (sender, receiver) = mpsc::channel();
    let (reader, _peer) = pair();
    sender.send(reader).unwrap();
    drop(receiver.recv().unwrap());
}

#[cfg(unix)]
#[test]
fn ack_timeout_closes_without_writing_end() {
    let (reader, mut peer) = pair_with_timeout(Duration::ZERO);
    handshake(&reader, &mut peer);
    reader.publish(Some(character("超时"))).unwrap();
    assert_eq!(peer.frame()["type"], "snapshot");
    peer.assert_eof();
    assert_eq!(
        reader.publish(Some(character("之后"))).unwrap_err(),
        ReaderError::Closed
    );
}

#[cfg(unix)]
#[test]
fn shutdown_closes_when_the_pipe_is_full() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    let text = "x".repeat(512 * 1024);
    reader
        .publish(Some(projection(
            "character",
            "角色甲",
            "聊天一",
            1,
            vec![row(0, "甲", &text, "user", false)],
        )))
        .unwrap();
    reader.shutdown();
    peer.drain_until_eof();
}

#[cfg(unix)]
#[test]
fn acknowledged_snapshot_wakes_the_waiter() {
    let (reader, mut peer) = pair();
    handshake(&reader, &mut peer);
    reader.publish(Some(character("已确认"))).unwrap();
    let snapshot = peer.frame();
    std::thread::scope(|scope| {
        let waiting = scope.spawn(|| reader.wait_for_acks(1, Duration::from_secs(2)));
        ack(&mut peer, &snapshot);
        waiting.join().unwrap().unwrap();
    });
    reader.wait_for_acks(1, Duration::from_secs(2)).unwrap();
}

#[cfg(unix)]
fn process_probe(pid: u32) -> Result<(), i32> {
    let pid = i32::try_from(pid).expect("pid fits in i32");
    assert!(pid > 0);
    let rc = unsafe { libc::kill(pid, 0) };
    if rc == 0 {
        Ok(())
    } else {
        Err(std::io::Error::last_os_error().raw_os_error().unwrap_or(-1))
    }
}

#[cfg(unix)]
struct StopSupervisor(crate::drive::Supervisor);

#[cfg(unix)]
impl Drop for StopSupervisor {
    fn drop(&mut self) {
        self.0.shutdown();
    }
}

#[cfg(unix)]
struct StopChild(Option<std::process::Child>);

#[cfg(unix)]
impl Drop for StopChild {
    fn drop(&mut self) {
        if let Some(mut child) = self.0.take() {
            if child.id() > 0 {
                let _ = child.kill();
            }
            let _ = child.wait();
        }
    }
}

#[cfg(unix)]
fn idle_sleep() -> std::process::Child {
    std::process::Command::new("/bin/sleep")
        .arg("30")
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .spawn()
        .expect("sleep")
}

#[cfg(unix)]
#[test]
fn shutdown_waits_for_the_child() {
    let (supervisor, pid) =
        crate::drive::supervise_program(Path::new("/bin/sleep"), &["30"]).unwrap();
    let supervisor = StopSupervisor(supervisor);
    assert!(process_probe(pid).is_ok());
    supervisor.0.shutdown();
    assert_eq!(process_probe(pid), Err(libc::ESRCH));
    let other = StopChild(Some(idle_sleep()));
    let other_pid = other.0.as_ref().unwrap().id();
    supervisor.0.shutdown();
    assert!(process_probe(other_pid).is_ok());
}

#[cfg(unix)]
#[test]
fn second_reap_does_not_signal_a_later_process() {
    let first = idle_sleep();
    let first_pid = first.id();
    let slot = crate::drive::child_slot(first);
    crate::drive::reap_slot(&slot);
    assert_eq!(process_probe(first_pid), Err(libc::ESRCH));
    let second = StopChild(Some(idle_sleep()));
    let second_pid = second.0.as_ref().unwrap().id();
    crate::drive::reap_slot(&slot);
    assert!(process_probe(second_pid).is_ok());
}

#[cfg(unix)]
fn pair_v2() -> (NativeReader, Peer, mpsc::Receiver<Value>) {
    let (parent_read, child_write) = std::io::pipe().unwrap();
    let (child_read, parent_write) = std::io::pipe().unwrap();
    let reader =
        crate::attach_with_timeout_version(parent_read, parent_write, 2, crate::drive::ACK_TIMEOUT);
    let (tx, rx) = mpsc::channel();
    assert!(reader.v2_bind(Arc::new(move |payload| tx.send(payload).is_ok())));
    (
        reader,
        Peer {
            to_parent: Some(child_write),
            from_parent: child_read,
            pending: Vec::new(),
        },
        rx,
    )
}

#[cfg(unix)]
fn ack_v2(peer: &mut Peer, frame: &Value) {
    peer.send(
        &json!({
            "v": 2,
            "type": "ack",
            "handle": frame["handle"],
            "epoch": frame["epoch"],
            "seq": frame["seq"]
        })
        .to_string(),
    );
}

#[cfg(unix)]
fn handshake_v2(reader: &NativeReader, peer: &mut Peer) -> Value {
    peer.send(r#"{"v":2,"type":"hello"}"#);
    let ready = peer.frame();
    assert_eq!(ready["v"], 2);
    assert_eq!(ready["type"], "ready");
    assert_eq!(
        ready["capabilities"],
        json!(["openExtensions", "send", "stop"])
    );
    peer.send(r#"{"v":2,"type":"subscribe"}"#);
    assert!(reader.publish(Some(character("初始"))).unwrap());
    let snapshot = peer.frame();
    assert_eq!(snapshot["v"], 2);
    assert_eq!(snapshot["seq"], 1);
    assert_eq!(snapshot["revision"], 1);
    ack_v2(peer, &snapshot);
    snapshot
}

#[cfg(unix)]
#[test]
fn v2_flag_and_capabilities() {
    assert!(crate::v2_flag_enabled(["--yy-native-reader-v2"]));
    assert!(!crate::v2_flag_enabled(["--yy-native-reader"]));
    assert!(!crate::v2_flag_enabled(["--yy-native-reader-v2=1"]));
    let (reader, mut peer, _rx) = pair_v2();
    peer.send(r#"{"v":2,"type":"hello"}"#);
    let ready = peer.frame();
    assert_eq!(
        ready["capabilities"],
        json!(["openExtensions", "send", "stop"])
    );
    peer.send(r#"{"v":2,"type":"subscribe"}"#);
    assert!(reader.publish(Some(character("快照"))).unwrap());
    let snapshot = peer.frame();
    assert_eq!(snapshot["v"], 2);
    assert_eq!(snapshot["type"], "snapshot");
    ack_v2(&mut peer, &snapshot);
}

#[cfg(unix)]
#[test]
fn v2_send_actions_dedup_replay_and_precheck() {
    let (reader, mut peer, rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"合成一句"}"#);
    let action = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(action["action"], "send");
    assert_eq!(action["actionId"], "a-1");
    assert_eq!(action["target"]["chatId"], "聊天一");
    assert_eq!(action["text"], "合成一句");
    peer.assert_idle();

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"合成一句"}"#);
    peer.assert_idle();
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-2","text":"另一句"}"#);
    let rejected = peer.frame();
    assert_eq!(rejected["action"], "send");
    assert_eq!(rejected["clientRequestId"], "req-2");
    assert_eq!(rejected["status"], "rejected");
    assert_eq!(rejected["reason"], "unavailable");
    assert!(rejected.get("text").is_none());

    assert!(reader.v2_result(json!({"actionId":"a-1","status":"accepted","generation":1})));
    let result = peer.frame();
    assert_eq!(
        result,
        json!({"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":1})
    );
    peer.assert_idle();

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"合成一句"}"#);
    let replay = peer.frame();
    assert_eq!(replay, result);
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-3","text":" /help "}"#);
    let command = peer.frame();
    assert_eq!(command["clientRequestId"], "req-3");
    assert_eq!(command["status"], "rejected");
    assert_eq!(command["reason"], "command");
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-2","text":"另一句"}"#);
    let replay_rejected = peer.frame();
    assert_eq!(replay_rejected["clientRequestId"], "req-2");
    assert_eq!(replay_rejected["status"], "rejected");
    assert_eq!(replay_rejected["reason"], "unavailable");
}

#[cfg(unix)]
#[test]
fn v2_stop_idempotence_and_generation_priority() {
    let (reader, mut peer, rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"一"}"#);
    let send_action = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(send_action["actionId"], "a-1");
    assert!(reader.v2_result(json!({"actionId":"a-1","status":"accepted","generation":1})));
    assert_eq!(peer.frame()["status"], "accepted");

    peer.send(r#"{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":1,"generation":1}"#);
    let stop_action = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(stop_action["action"], "stop");
    assert_eq!(stop_action["actionId"], "a-2");
    assert_eq!(stop_action["generation"], 1);
    peer.send(r#"{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":1,"generation":1}"#);
    peer.assert_idle();
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());
    assert!(reader.v2_result(json!({"actionId":"a-2","status":"accepted","generation":1})));
    let stopped = peer.frame();
    assert_eq!(
        stopped,
        json!({"v":2,"type":"result","action":"stop","generation":1,"status":"accepted"})
    );

    assert!(reader.publish(Some(character("更新"))).unwrap());
    let snapshot2 = peer.frame();
    assert_eq!(snapshot2["revision"], 2);
    assert_eq!(snapshot2["seq"], 2);
    ack_v2(&mut peer, &snapshot2);
    peer.send(r#"{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":2,"generation":1}"#);
    assert_eq!(peer.frame(), stopped);
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":2,"clientRequestId":"req-2","text":"二"}"#);
    let send2 = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(send2["actionId"], "a-3");
    assert!(reader.v2_result(json!({"actionId":"a-3","status":"accepted","generation":2})));
    assert_eq!(peer.frame()["status"], "accepted");

    peer.send(r#"{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":2,"generation":1}"#);
    let old = peer.frame();
    assert_eq!(old["action"], "stop");
    assert_eq!(old["generation"], 1);
    assert_eq!(old["status"], "rejected");
    assert_eq!(old["reason"], "generation");
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":2,"generation":3}"#);
    let unknown = peer.frame();
    assert_eq!(unknown["generation"], 3);
    assert_eq!(unknown["status"], "rejected");
    assert_eq!(unknown["reason"], "unavailable");
}

#[cfg(unix)]
#[test]
fn v2_open_extensions_present_and_result() {
    let (reader, mut peer, rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    peer.send(r#"{"v":2,"type":"openExtensions","handle":"h-1","epoch":1,"revision":1}"#);
    let action = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(action["action"], "openExtensions");
    assert_eq!(action["actionId"], "a-1");
    assert_eq!(action["target"]["kind"], "character");
    peer.send(r#"{"v":2,"type":"openExtensions","handle":"h-1","epoch":1,"revision":1}"#);
    let busy = peer.frame();
    assert_eq!(busy["action"], "openExtensions");
    assert_eq!(busy["status"], "rejected");
    assert_eq!(busy["reason"], "unavailable");

    assert!(reader.v2_result(json!({"actionId":"a-1","status":"accepted"})));
    let without_present = peer.frame();
    assert_eq!(without_present["status"], "rejected");
    assert_eq!(without_present["reason"], "unavailable");

    peer.send(r#"{"v":2,"type":"openExtensions","handle":"h-1","epoch":1,"revision":1}"#);
    let second = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(second["actionId"], "a-2");
    assert!(reader.v2_check_present("a-2"));
    assert!(reader.v2_confirm_present("a-2"));
    assert!(!reader.v2_check_present("a-2"));
    assert!(reader.v2_result(json!({"actionId":"a-2","status":"accepted"})));
    let accepted = peer.frame();
    assert_eq!(
        accepted,
        json!({"v":2,"type":"result","action":"openExtensions","status":"accepted"})
    );
}

#[cfg(unix)]
#[test]
fn v2_binding_is_single_and_stale_results_are_ignored() {
    let (reader, mut peer, rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    assert!(!reader.v2_bind(Arc::new(|_| true)));
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"一"}"#);
    let action = rx.recv_timeout(Duration::from_secs(1)).unwrap();
    assert_eq!(action["actionId"], "a-1");
    reader.leave();
    let end = peer.frame();
    assert_eq!(end["type"], "end");
    assert_eq!(end["reason"], "changed");
    assert!(!reader.v2_bind(Arc::new(|_| true)));
    assert!(!reader.v2_result(json!({"actionId":"a-1","status":"accepted","generation":1})));
    peer.assert_idle();
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());
}

#[cfg(unix)]
#[test]
fn v2_identity_and_ended_handle() {
    let (reader, mut peer, rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":2,"clientRequestId":"req-1","text":"一"}"#);
    let stale = peer.frame();
    assert_eq!(stale["status"], "rejected");
    assert_eq!(stale["reason"], "identity");
    assert!(rx.recv_timeout(Duration::from_millis(50)).is_err());

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-2","text":"二"}"#);
    assert_eq!(
        rx.recv_timeout(Duration::from_secs(1)).unwrap()["actionId"],
        "a-1"
    );
    assert!(reader.publish(Some(character("换"))).unwrap());
    assert_eq!(peer.frame()["type"], "snapshot");
    reader.leave();
    let end = peer.frame();
    assert_eq!(end["type"], "end");
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-2","text":"二"}"#);
    peer.assert_idle();
}

#[cfg(unix)]
#[test]
fn v2_send_high_water_and_recent_capacity() {
    let (reader, mut peer, _rx) = pair_v2();
    handshake_v2(&reader, &mut peer);
    for number in 1..=65 {
        peer.send(
            &json!({
                "v": 2,
                "type": "send",
                "handle": "h-1",
                "epoch": 1,
                "revision": 1,
                "clientRequestId": format!("req-{number}"),
                "text": "/skip"
            })
            .to_string(),
        );
        let result = peer.frame();
        assert_eq!(result["clientRequestId"], format!("req-{number}"));
        assert_eq!(result["reason"], "command");
    }
    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-65","text":"/skip"}"#);
    let replay = peer.frame();
    assert_eq!(replay["clientRequestId"], "req-65");
    assert_eq!(replay["reason"], "command");

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"/skip"}"#);
    let evicted = peer.frame();
    assert_eq!(evicted["clientRequestId"], "req-1");
    assert_eq!(evicted["status"], "rejected");
    assert_eq!(evicted["reason"], "unavailable");

    peer.send(r#"{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-66","text":"/skip"}"#);
    let new = peer.frame();
    assert_eq!(new["clientRequestId"], "req-66");
    assert_eq!(new["reason"], "command");
}
