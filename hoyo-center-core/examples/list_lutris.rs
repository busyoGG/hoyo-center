fn main() {
    for entry in hoyo_center_core::launch::discover_lutris() {
        println!(
            "{}\t{}\t{}\t{}",
            entry.name,
            entry.tool,
            entry.path.display(),
            entry.error.unwrap_or_default()
        );
    }
}
