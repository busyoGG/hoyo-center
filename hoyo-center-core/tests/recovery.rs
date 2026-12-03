use anyhow::Result;
use hoyo_center_core::*;
use md5::{Digest, Md5};
use serde_json::{Value, json};
use sha2::Sha256;
use std::{fs, os::unix::fs::MetadataExt, path::Path, sync::Arc};
fn identity(p: &Path) -> Result<Value> {
    let m = fs::metadata(p)?;
    Ok(json!([m.dev(), m.ino()]))
}
fn digest(v: &Value) -> String {
    let mut p = v.clone();
    p.as_object_mut().unwrap().remove("plan_digest");
    hex::encode(Sha256::digest(serde_json::to_vec(&p).unwrap()))
}
#[tokio::test]
async fn python_journal_crash_recovery_does_not_redownload_or_replace_existing_target() -> Result<()>
{
    for stage in [
        "empty-job",
        "payload",
        "spool",
        "stale-temp",
        "extra-file",
        "published",
        "registered-before-receipt",
        "foreign-target",
    ] {
        let t = tempfile::tempdir()?;
        let games = json!([{"code":"hyg","dir":null,"config":null}]);
        fs::write(t.path().join("games.json"), games.to_string())?;
        fs::write(
            t.path().join("config.json"),
            json!({"cacheDir":"cache"}).to_string(),
        )?;
        let e = Engine::open(t.path().into())?;
        let id = uuid::Uuid::new_v4().to_string();
        let target = t.path().join("PetitPlanet Game");
        let job = t.path().join(format!(".hoyo-install-{id}"));
        let data = b"offline complete existing payload";
        let mut plan = json!({"schema_version":1,"plan_id":id,"code":"hyg","region":"cn","version":"1.0.0","build_id":"fixture","categories":["game"],"assets":[{"path":"PetitPlanet.exe","size":data.len(),"md5":hex::encode(Md5::digest(data)),"chunks":[{"url":"http://127.0.0.1:9/never-request","size":data.len(),"compressed_size":data.len(),"offset":0,"encoding":"raw","md5":hex::encode(Md5::digest(data))}]}],"target":{"absolute":target,"parent":t.path(),"leaf":"PetitPlanet Game","parent_identity":identity(t.path())?,"initial_identity":null},"registration_snapshot":{"code":"hyg","dir":null,"config":null}});
        plan["plan_digest"] = json!(digest(&plan));
        let mut journal = json!({"state":"verifying"});
        fs::create_dir(&job)?;
        if stage != "empty-job" {
            fs::create_dir(job.join("payload"))?;
            fs::write(job.join("payload/PetitPlanet.exe"), data)?;
            fs::write(
                job.join("payload/config.ini"),
                "[General]
game_version=1.0.0
",
            )?;
            journal["job_identity"] = identity(&job)?;
            journal["payload_identity"] = identity(&job.join("payload"))?;
        }
        let stale = format!(".hoyo-{}", uuid::Uuid::new_v4());
        if stage == "stale-temp" {
            fs::write(job.join("payload").join(&stale), b"crashed temporary bytes")?;
        }
        if stage == "extra-file" {
            fs::write(job.join("payload/unknown.exe"), b"not in manifest")?;
        }
        if stage == "spool" {
            fs::remove_file(job.join("payload/PetitPlanet.exe"))?;
            let spool = job.join("spool");
            fs::create_dir(&spool)?;
            let md5 = hex::encode(Md5::digest(data));
            let name = format!(
                "{}.chunk",
                hex::encode(Sha256::digest(
                    format!("http://127.0.0.1:9/never-request:{md5}").as_bytes()
                ))
            );
            fs::write(spool.join(name), data)?;
        }
        if stage == "published" || stage == "registered-before-receipt" {
            fs::rename(job.join("payload"), &target)?;
            journal["state"] = json!("publishing");
        }
        if stage == "registered-before-receipt" {
            e.config.register("hyg", &target)?;
        }
        if stage == "foreign-target" {
            fs::create_dir(&target)?;
            fs::write(target.join("keep"), b"untouched")?;
        }
        fs::create_dir(t.path().join("install-jobs"))?;
        fs::write(
            t.path().join(format!("install-jobs/{id}.json")),
            json!({"plan":plan,"journal":journal}).to_string(),
        )?;
        let mut command = Command::new(Operation::InstallRetry, Some("hyg".into()));
        command.plan_id = Some(id);
        command.plan_digest = plan["plan_digest"].as_str().map(str::to_owned);
        let result = e.execute(command, Arc::new(|_| {})).await;
        if stage == "empty-job" {
            assert!(result.is_err());
            assert!(
                job.join("identity.json").is_file(),
                "crash before identity must remain retryable"
            );
        } else if stage == "extra-file" {
            assert!(result.is_err());
            assert!(!target.exists());
            assert!(job.join("payload/unknown.exe").exists());
        } else if stage == "foreign-target" {
            assert!(result.is_err());
            assert_eq!(fs::read(target.join("keep"))?, b"untouched");
        } else {
            assert_eq!(result?[0].state.as_deref(), Some("registered"));
            assert_eq!(fs::read(target.join("PetitPlanet.exe"))?, data);
            assert_eq!(e.config.directory("hyg")?, target);
            assert!(!target.join(&stale).exists());
        }
    }
    Ok(())
}
