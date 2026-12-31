fn main() {
    if let Err(error) = yy_native_reader::accept_sibling_snapshot() {
        eprintln!("yy-native-reader accept: {error}");
        std::process::exit(1);
    }
}
