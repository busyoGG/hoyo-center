use super::*;
use anyhow::{Context, Result};
use serde_yaml::Value as Y;
use std::{
    fs,
    path::{Path, PathBuf},
};
#[derive(Clone, Debug)]
pub struct ImportPreview {
    pub profile: LaunchProfile,
    pub recognized: Vec<String>,
    pub unsupported: Vec<String>,
    pub missing: Vec<String>,
}
fn merge(a: &mut Y, b: Y) {
    if b.is_mapping() && !a.is_mapping() {
        *a = Y::Mapping(Default::default());
    }
    if let (Some(a), Some(b)) = (a.as_mapping_mut(), b.as_mapping()) {
        for (k, v) in b {
            if v.is_mapping() {
                merge(
                    a.entry(k.clone()).or_insert(Y::Mapping(Default::default())),
                    v.clone(),
                );
            } else {
                a.insert(k.clone(), v.clone());
            }
        }
    }
}
fn string(v: &Y, section: &str, key: &str) -> Option<String> {
    v[section][key]
        .as_str()
        .filter(|s| !s.is_empty())
        .map(str::to_owned)
}
fn path(v: &Y, section: &str, key: &str) -> PathBuf {
    string(v, section, key)
        .map(PathBuf::from)
        .unwrap_or_default()
}
pub(super) fn effective_config(file: &Path) -> Result<(Y, Vec<String>)> {
    let data: Y = serde_yaml::from_slice(&fs::read(file)?)?;
    let mut effective = Y::Mapping(Default::default());
    let mut unsupported = vec![];
    // Lutris per-game configuration inherits runner and system defaults.
    let root = file
        .parent()
        .context("配置没有父目录")?
        .parent()
        .context("配置没有根目录")?;
    for p in [root.join("system.yml"), root.join("runners/wine.yml")] {
        if p.exists() {
            match serde_yaml::from_slice(&fs::read(&p)?) {
                Ok(v) => merge(&mut effective, v),
                Err(_) => unsupported.push(format!("无法读取继承配置：{}", p.display())),
            }
        }
    }
    merge(&mut effective, data);
    Ok((effective, unsupported))
}

pub fn import_lutris(file: &Path, game: &str) -> Result<ImportPreview> {
    let (effective, mut unsupported) = effective_config(file)?;
    let mut c = Compatibility::new();
    c.executable = path(&effective, "game", "exe");
    c.prefix = path(&effective, "game", "prefix");
    c.working_directory = path(&effective, "game", "working_dir");
    if let Some(a) = string(&effective, "game", "args") {
        match shell_words::split(&a) {
            Ok(a) => c.arguments = a,
            Err(_) => unsupported.push("入口参数无法解析".into()),
        }
    }
    if let Some(a) = string(&effective, "system", "prefix_command") {
        match shell_words::split(&a) {
            Ok(a) => c.wrapper = a,
            Err(_) => unsupported.push("命令包装器无法解析".into()),
        }
    }
    c.wait_for_pre = effective["system"]["prelaunch_wait"]
        .as_bool()
        .unwrap_or(false);
    c.pre_script = string(&effective, "system", "prelaunch_command").map(PathBuf::from);
    c.post_script = string(&effective, "system", "postexit_command").map(PathBuf::from);
    for (label, p) in [
        ("启动前脚本", &c.pre_script),
        ("结束后脚本", &c.post_script),
    ] {
        if let Some(p) = p
            && !p.is_file()
        {
            unsupported.push(format!(
                "{label}不是直接脚本路径，需要手动调整：{}",
                p.display()
            ));
        }
    }
    c.gamemode = effective["system"]["gamemode"].as_bool().unwrap_or(false);
    c.mangohud = effective["system"]["mangohud"].as_bool().unwrap_or(false);
    if effective["system"]["gamescope"].as_bool() == Some(true) {
        c.gamescope = vec!["gamescope".into()];
        if let Some(flags) = string(&effective, "system", "gamescope_flags") {
            c.gamescope.extend(shell_words::split(&flags)?);
        }
    }
    if let Some(env) = effective["system"]["env"].as_mapping() {
        for (k, v) in env {
            if let Some(k) = k.as_str() {
                let value = if let Some(s) = v.as_str() {
                    s.into()
                } else {
                    serde_yaml::to_string(v)?.trim().into()
                };
                c.environment.insert(k.into(), value);
            }
        }
    }
    if let Some(o) = effective["wine"]["overrides"].as_mapping() {
        c.dll_overrides = o
            .iter()
            .filter_map(|(k, v)| Some(format!("{}={}", k.as_str()?, v.as_str()?)))
            .collect::<Vec<_>>()
            .join(";");
    }
    if let Some(value) = effective["wine"].get("dpi").filter(|v| !v.is_null()) {
        let dpi = value
            .as_u64()
            .and_then(|v| u32::try_from(v).ok())
            .or_else(|| value.as_str().and_then(|v| v.parse::<u32>().ok()));
        if let Some(dpi) = dpi.filter(|v| (48..=768).contains(v)) {
            c.dpi = Some(dpi);
        } else {
            unsupported.push("wine.dpi：无效 DPI，请手动填写 48–768".into());
        }
    }
    let version = string(&effective, "wine", "version").unwrap_or_else(|| "system".into());
    let tools = discover_tools();
    let tool = tools.iter().find(|t| t.name == version).or_else(|| {
        if version == "system" {
            tools.iter().find(|t| t.runner == Runner::Wine)
        } else {
            None
        }
    });
    if let Some(t) = tool {
        c.tool = t.path.clone();
        c.runner = t.runner;
    } else {
        unsupported.push(format!("兼容工具别名需手动选择：{version}"));
    }
    if c.runner == Runner::Proton {
        c.umu = find_tool("umu-run").unwrap_or_default();
    }
    let supported = [
        ("game", vec!["exe", "prefix", "args", "working_dir"]),
        (
            "system",
            vec![
                "env",
                "prefix_command",
                "prelaunch_command",
                "prelaunch_wait",
                "postexit_command",
                "gamemode",
                "mangohud",
                "gamescope",
                "gamescope_flags",
            ],
        ),
        ("wine", vec!["version", "overrides", "dpi"]),
    ];
    for (section, keys) in supported {
        if let Some(map) = effective[section].as_mapping() {
            for (k, v) in map {
                if let Some(k) = k.as_str()
                    && !keys.contains(&k)
                    && !v.is_null()
                {
                    unsupported.push(format!("{section}.{k}"));
                }
            }
        }
    }
    if let Some(map) = effective.as_mapping() {
        for (k, _) in map {
            if let Some(k) = k.as_str()
                && !["game", "system", "wine"].contains(&k)
            {
                unsupported.push(format!("顶层字段 {k}"));
            }
        }
    }
    if !c.wrapper.is_empty() && (c.gamemode || c.mangohud || !c.gamescope.is_empty()) {
        unsupported.push("包装器与性能开关可能重复，请手动核对".into());
    }
    let mut missing = vec![];
    if !c.executable.is_file() {
        missing.push("入口程序".into())
    }
    if c.prefix.as_os_str().is_empty() {
        missing.push("Prefix 路径".into())
    }
    if c.tool.as_os_str().is_empty() {
        missing.push("兼容工具".into())
    }
    if c.runner == Runner::Proton && c.umu.as_os_str().is_empty() {
        missing.push("umu-run".into())
    }
    let name = file
        .file_stem()
        .unwrap_or_default()
        .to_string_lossy()
        .into_owned();
    Ok(ImportPreview {
        profile: LaunchProfile {
            id: uuid::Uuid::new_v4().to_string(),
            game: game.into(),
            name,
            method: LaunchMethod::Compatibility(Box::new(c)),
        },
        recognized: vec![
            "入口、参数、Prefix、环境变量、包装器、前后脚本和等待选项（含可读取的继承值）".into(),
        ],
        unsupported,
        missing,
    })
}
