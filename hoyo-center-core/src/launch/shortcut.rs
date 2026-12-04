use super::*;
use anyhow::{Context, Result, bail};
use sha2::{Digest, Sha256};
use std::{
    fs,
    os::unix::fs::PermissionsExt,
    path::{Path, PathBuf},
};

#[derive(Clone)]
pub struct Locations {
    pub applications: PathBuf,
    pub desktop: Option<PathBuf>,
    pub icons: PathBuf,
}
impl Locations {
    pub fn discover() -> Self {
        let home = PathBuf::from(std::env::var_os("HOME").unwrap_or_default());
        let data = std::env::var_os("XDG_DATA_HOME")
            .filter(|v| !v.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| home.join(".local/share"));
        let config = std::env::var_os("XDG_CONFIG_HOME")
            .filter(|v| !v.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| home.join(".config"));
        let desktop = fs::read_to_string(config.join("user-dirs.dirs"))
            .ok()
            .and_then(|s| desktop_path(&s, &home))
            .filter(|p| p.is_dir() && p != &home);
        Self {
            applications: data.join("applications"),
            desktop,
            icons: data.join("hoyo-center/icons"),
        }
    }
}
fn desktop_path(contents: &str, home: &Path) -> Option<PathBuf> {
    let value = contents
        .lines()
        .map(str::trim)
        .find_map(|s| s.strip_prefix("XDG_DESKTOP_DIR="))?;
    let value = value.strip_prefix('"')?.strip_suffix('"')?;
    let brace_home = ["$", "{HOME}/"].concat();
    let value = if let Some(rest) = value.strip_prefix("$HOME/") {
        format!("{}/{}", home.display(), rest)
    } else if let Some(rest) = value.strip_prefix(&brace_home) {
        format!("{}/{}", home.display(), rest)
    } else {
        value.to_owned()
    };
    let mut decoded = String::new();
    let mut chars = value.chars();
    while let Some(c) = chars.next() {
        if c == '\\' {
            decoded.push(chars.next()?);
        } else {
            decoded.push(c);
        }
    }
    let path = PathBuf::from(decoded);
    path.is_absolute().then_some(path)
}
fn string_value(s: &str) -> String {
    s.replace('\\', "\\\\")
        .replace('\n', "\\n")
        .replace('\r', "\\r")
        .replace('\t', "\\t")
}
fn argument(p: &str) -> String {
    let mut quoted = String::from("\"");
    for c in p.chars() {
        if matches!(c, '\\' | '"' | '$' | '\x60') {
            quoted.push('\\');
        }
        if c == '%' {
            quoted.push('%');
        }
        quoted.push(c);
    }
    quoted.push('"');
    string_value(&quoted)
}
#[derive(Clone)]
pub struct Shortcut {
    pub game: String,
    pub profile: Option<LaunchProfile>,
    pub data: PathBuf,
    pub executable: PathBuf,
}
impl Shortcut {
    pub fn name(&self) -> String {
        let name = crate::config::info(&self.game)
            .map(|g| g.0)
            .unwrap_or(&self.game);
        match &self.profile {
            Some(p) => format!("{name} — {}", p.name),
            None => name.into(),
        }
    }
    fn identity(&self) -> Result<String> {
        crate::config::info(&self.game)?;
        let data = fs::canonicalize(&self.data)?;
        let hash = hex::encode(Sha256::digest(data.as_os_str().as_encoded_bytes()));
        let binding = match &self.profile {
            Some(p) => {
                if p.game != self.game {
                    bail!("启动方案不属于当前游戏")
                };
                uuid::Uuid::parse_str(&p.id)?.to_string()
            }
            None => "default".into(),
        };
        Ok(format!(
            "hoyo-center-{}-{}-{binding}",
            &hash[..16],
            self.game
        ))
    }
    pub fn filename(&self) -> Result<String> {
        Ok(format!("{}.desktop", self.identity()?))
    }
    fn contents(&self, icon: &Path) -> Result<String> {
        // GIO checks argv[0] before expanding %% field escapes. Keep that token
        // fixed when the application path contains a percent sign; env execs it
        // as an argument after expansion, without a shell.
        let executable = fs::canonicalize(&self.executable)?;
        if executable.as_os_str().as_encoded_bytes().contains(&b'%')
            && executable.as_os_str().as_encoded_bytes().contains(&b'=')
        {
            bail!(
                "程序路径同时含 % 和 =，桌面启动器无法可靠执行；请将程序移到不含这些字符的路径再创建快捷方式"
            )
        }
        let mut argv = if executable.as_os_str().as_encoded_bytes().contains(&b'%') {
            vec!["/usr/bin/env".to_owned(), "--".to_owned()]
        } else {
            vec![]
        };
        argv.extend(vec![
            executable.to_string_lossy().into_owned(),
            "--launch".into(),
            self.game.clone(),
            "--data-dir".into(),
            fs::canonicalize(&self.data)?.to_string_lossy().into_owned(),
        ]);
        if let Some(p) = &self.profile {
            argv.extend(["--profile".into(), p.id.clone()]);
        }
        let exec = argv
            .iter()
            .map(|v| argument(v))
            .collect::<Vec<_>>()
            .join(" ");
        Ok(format!(
            "[Desktop Entry]\nType=Application\nName={}\nExec={exec}\nIcon={}\nTerminal=false\nCategories=Game;\nX-Hoyo-Center-Shortcut={}\n",
            string_value(&self.name()),
            string_value(&icon.to_string_lossy()),
            self.identity()?
        ))
    }
    pub fn create(
        &self,
        locations: &Locations,
        menu: bool,
        desktop: bool,
        icon: &[u8],
    ) -> Result<Vec<(PathBuf, Result<()>)>> {
        if !menu && !desktop {
            bail!("请至少选择一个快捷方式位置")
        }
        let name = self.filename()?;
        fs::create_dir_all(&locations.icons)?;
        let icon_path = locations.icons.join(format!("{}.jpg", self.game));
        crate::filesystem::Directory::open(&locations.icons)?
            .replace(Path::new(icon_path.file_name().unwrap()), icon)?;
        let content = self.contents(&icon_path)?;
        let marker = format!("X-Hoyo-Center-Shortcut={}", self.identity()?);
        let mut targets = vec![];
        if menu {
            targets.push((locations.applications.clone(), false));
        }
        if desktop {
            targets.push((
                locations
                    .desktop
                    .clone()
                    .context("桌面目录未配置或不存在")?,
                true,
            ));
        }
        Ok(targets
            .into_iter()
            .map(|(dir, executable)| {
                let target = dir.join(&name);
                let result = (|| {
                    fs::create_dir_all(&dir)?;
                    if target.exists() && !fs::read_to_string(&target)?.lines().any(|l| l == marker)
                    {
                        bail!("目标不是本工具生成的快捷方式，未覆盖")
                    }
                    let resolved_dir = fs::canonicalize(&dir)?;
                    crate::filesystem::Directory::open(&resolved_dir)?
                        .replace(Path::new(&name), content.as_bytes())?;
                    fs::set_permissions(
                        &target,
                        fs::Permissions::from_mode(if executable { 0o755 } else { 0o644 }),
                    )?;
                    Ok(())
                })();
                (target, result)
            })
            .collect())
    }
}
