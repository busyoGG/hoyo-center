// Read-only official metadata probe. Never starts a transfer or writes user data.
use hoyo_center_core::{Engine, config::Config};
#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let root = std::env::current_dir()?;
    let engine = Engine::open(root.clone())?;
    let config = Config::load(root)?;
    for g in config.games()? {
        let (id, branches) = engine.catalog.branches(&g.code).await?;
        println!(
            "{} id={} release={} predownload={}",
            g.code, id, branches["main"]["tag"], branches["pre_download"]["tag"]
        );
        if std::env::args().any(|s| s == g.code) {
            let c = engine.catalog.content(&g.code, None, false).await?;
            println!(
                "{} {} assets={} categories={:?} bytes={}",
                c.code,
                c.version,
                c.assets.len(),
                c.categories,
                c.assets.iter().map(|a| a.size).sum::<u64>()
            );
        }
    }
    Ok(())
}
