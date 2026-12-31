use std::io::{self, Write};
use std::path::PathBuf;
use tt_adapter_storage_core::FileChatRepository;

#[tokio::main(flavor = "current_thread")]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let path = PathBuf::from(std::env::args_os().nth(1).ok_or("缺少存档路径")?);
    if path.extension().is_none_or(|ext| ext != "jsonl") || !path.is_file() {
        return Err("需要 JSONL 存档文件".into());
    }
    let history = FileChatRepository::read_transcript(&path).await?;
    let mut output = io::BufWriter::new(io::stdout().lock());
    serde_json::to_writer(&mut output, &history)?;
    output.flush()?;
    Ok(())
}
