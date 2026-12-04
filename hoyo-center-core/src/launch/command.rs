use super::*;
use anyhow::{Context, Result, bail};
use std::os::unix::fs::PermissionsExt;
use std::{
    collections::BTreeMap,
    fs,
    path::{Path, PathBuf},
};

pub fn find_tool(name: &str) -> Option<PathBuf> {
    let path = PathBuf::from(name);
    if path.components().count() > 1 {
        return is_executable(&path).then_some(path);
    }
    std::env::split_paths(&std::env::var_os("PATH").unwrap_or_default())
        .map(|p| p.join(name))
        .find(|p| is_executable(p))
}
pub fn is_executable(path: &Path) -> bool {
    path.is_file() && fs::metadata(path).is_ok_and(|m| m.permissions().mode() & 0o111 != 0)
}
pub fn script_command(path: &Path) -> Result<LaunchCommand> {
    if !is_executable(path) {
        bail!("脚本不存在或不可执行：{}", path.display())
    }
    use std::io::Read;
    let mut header = [0; 2];
    fs::File::open(path)?.read_exact(&mut header)?;
    if &header != b"#!" {
        bail!("脚本需要解释器声明（#!）")
    }
    let path = fs::canonicalize(path)?;
    Ok(LaunchCommand {
        argv: vec![path.to_string_lossy().into()],
        cwd: path.parent().unwrap().into(),
        environment: std::env::vars().collect(),
    })
}
pub fn build_snapshot(profile: &LaunchProfile) -> Result<LaunchSnapshot> {
    match &profile.method {
        LaunchMethod::Script { script } => Ok(LaunchSnapshot {
            profile: profile.clone(),
            command: script_command(script)?,
            dpi_setup: None,
            pre: None,
            post: None,
            wait_for_pre: false,
        }),
        LaunchMethod::Compatibility(c) => {
            if c.dpi.is_some_and(|dpi| !(48..=768).contains(&dpi)) {
                bail!("DPI 请输入 48–768 之间的整数，或留空保持 Prefix 原值")
            }
            if c.prefix.as_os_str().is_empty() {
                bail!("请选择或填写 Prefix 路径")
            }
            if c.prefix.exists() && !c.prefix.is_dir() {
                bail!("Prefix 路径是文件，请选择目录路径")
            }
            if !c.executable.is_file() {
                bail!("入口程序不存在")
            }
            let tool = if c.runner == Runner::Proton {
                if !c.tool.is_dir() {
                    bail!("请选择 Proton 目录")
                }
                fs::canonicalize(&c.tool)?
            } else {
                let p = resolve(&c.tool, "Wine")?;
                if !is_executable(&p) {
                    bail!("Wine 需要可执行文件，而不是目录")
                }
                p
            };
            for (name, enabled) in [
                ("gamescope", !c.gamescope.is_empty()),
                ("gamemoderun", c.gamemode),
                ("mangohud", c.mangohud),
            ] {
                if enabled
                    && c.wrapper
                        .iter()
                        .any(|s| Path::new(s).file_name().is_some_and(|n| n == name))
                {
                    bail!("命令包装器与 {name} 开关重复，请保留一种配置")
                }
            }
            let mut env: BTreeMap<String, String> = std::env::vars().collect();
            let mut argv = vec![];
            let dpi_runner;
            for wrapper in [&c.wrapper[..], &c.gamescope[..]] {
                if !wrapper.is_empty() {
                    let p = find_tool(&wrapper[0]).context("命令包装器不存在")?;
                    argv.push(p.to_string_lossy().into());
                    argv.extend_from_slice(&wrapper[1..]);
                }
            }
            if !c.gamescope.is_empty() {
                argv.push("--".into());
            }
            if c.gamemode {
                argv.push(
                    find_tool("gamemoderun")
                        .context("未安装 GameMode")?
                        .to_string_lossy()
                        .into(),
                );
            }
            match c.runner {
                Runner::Wine => {
                    if c.mangohud {
                        argv.push(
                            find_tool("mangohud")
                                .context("未安装 MangoHud")?
                                .to_string_lossy()
                                .into(),
                        );
                    }
                    dpi_runner = tool.to_string_lossy().into_owned();
                    argv.push(dpi_runner.clone());
                }
                Runner::Proton => {
                    let umu = if c.umu.as_os_str().is_empty() {
                        discover_umu().context("未找到 umu-run，请安装 umu 或手动选择路径")?
                    } else {
                        resolve(&c.umu, "umu-run")?
                    };
                    if !tool.join("proton").is_file() {
                        bail!("请选择包含 proton 文件的 Proton 目录")
                    }
                    env.insert("PROTONPATH".into(), tool.to_string_lossy().into());
                    env.insert(
                        "GAMEID".into(),
                        if c.game_id.trim().is_empty() {
                            "umu-default".into()
                        } else {
                            c.game_id.clone()
                        },
                    );
                    dpi_runner = umu.to_string_lossy().into_owned();
                    argv.push(dpi_runner.clone());
                }
            }
            for k in ["WINEPREFIX", "PROTONPATH"] {
                if c.environment.contains_key(k) {
                    bail!("请通过兼容工具和 Prefix 字段设置 {k}，不要在环境变量中覆盖")
                }
            }
            if !c.dll_overrides.is_empty() {
                env.insert("WINEDLLOVERRIDES".into(), c.dll_overrides.clone());
            }
            env.extend(c.environment.clone());
            if c.mangohud {
                env.insert("MANGOHUD".into(), "1".into());
                if !c.mangohud_config.as_os_str().is_empty() {
                    if !c.mangohud_config.is_file() {
                        bail!("MangoHud 配置文件不存在，请重新选择")
                    }
                    let config = fs::canonicalize(&c.mangohud_config)?;
                    // An explicit file must win over inherited inline configuration.
                    env.remove("MANGOHUD_CONFIG");
                    env.insert(
                        "MANGOHUD_CONFIGFILE".into(),
                        config.to_string_lossy().into(),
                    );
                }
            }
            env.insert(
                "WINEPREFIX".into(),
                std::path::absolute(&c.prefix)?.to_string_lossy().into(),
            );
            argv.push(fs::canonicalize(&c.executable)?.to_string_lossy().into());
            argv.extend(c.arguments.clone());
            let cwd = if c.working_directory.as_os_str().is_empty() {
                fs::canonicalize(&c.executable)?.parent().unwrap().into()
            } else {
                fs::canonicalize(&c.working_directory).context("工作目录不存在")?
            };
            let pre = c.pre_script.as_deref().map(script_command).transpose()?;
            let post = c.post_script.as_deref().map(script_command).transpose()?;
            Ok(LaunchSnapshot {
                profile: profile.clone(),
                dpi_setup: c.dpi.map(|dpi| LaunchCommand {
                    argv: vec![
                        dpi_runner,
                        "reg.exe".into(),
                        "add".into(),
                        r"HKCU\Control Panel\Desktop".into(),
                        "/v".into(),
                        "LogPixels".into(),
                        "/t".into(),
                        "REG_DWORD".into(),
                        "/d".into(),
                        dpi.to_string(),
                        "/f".into(),
                    ],
                    cwd: cwd.clone(),
                    environment: env.clone(),
                }),
                command: LaunchCommand {
                    argv,
                    cwd,
                    environment: env,
                },
                pre,
                post,
                wait_for_pre: c.wait_for_pre,
            })
        }
    }
}
fn resolve(path: &Path, label: &str) -> Result<PathBuf> {
    if path.is_dir() {
        return Ok(fs::canonicalize(path)?);
    }
    find_tool(&path.to_string_lossy())
        .map(fs::canonicalize)
        .transpose()?
        .with_context(|| format!("{label}不存在或不可执行"))
}
