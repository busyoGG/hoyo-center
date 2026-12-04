fn main() {
    for tool in hoyo_center_core::launch::discover_tools() {
        println!("{:?}\t{}\t{}", tool.runner, tool.name, tool.path.display());
    }
}
