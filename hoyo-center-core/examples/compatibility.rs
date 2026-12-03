// Read-only compatibility inspection of existing plans and bundle indexes.
use anyhow::{Result, ensure};
use hoyo_center_core::{Engine, cache::Cache};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::{
    fs,
    sync::{Arc, atomic::AtomicBool},
};
fn main() -> Result<()> {
    let e = Engine::open(std::env::current_dir()?)?;
    let jobs = e.config.work.join("install-jobs");
    for p in fs::read_dir(jobs)? {
        let p = p?.path();
        if p.file_stem()
            .and_then(|s| s.to_str())
            .is_none_or(|s| uuid::Uuid::parse_str(s).is_err())
        {
            continue;
        }
        let v: Value = serde_json::from_slice(&fs::read(p)?)?;
        let mut plan = v["plan"].clone();
        let expected = plan.as_object_mut().unwrap().remove("plan_digest").unwrap();
        ensure!(
            hex::encode(Sha256::digest(serde_json::to_vec(&plan)?)) == expected.as_str().unwrap(),
            "legacy digest mismatch"
        );
        println!(
            "{} {} {} digest compatible",
            plan["code"], plan["version"], v["journal"]["state"]
        );
    }
    for game in e.config.games()? {
        let Some(version) = game.version else {
            continue;
        };
        let cache = Cache::new(
            &e.config,
            &game.code,
            &version,
            e.catalog.client.clone(),
            Arc::new(AtomicBool::new(false)),
            Arc::new(|_| {}),
            0,
        )?;
        if let Some(index) = cache.index() {
            println!(
                "{} {} pack={} entries={} trusted={}",
                game.code,
                version,
                index.size,
                index.entries.len(),
                cache.fast_complete()
            );
        }
    }
    Ok(())
}
