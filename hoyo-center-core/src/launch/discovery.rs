use super::*;
use std::{
    collections::HashSet,
    fs,
    path::{Path, PathBuf},
};

#[derive(Clone, Debug)]
pub struct Tool {
    pub name: String,
    pub path: PathBuf,
    pub runner: Runner,
}

/// Resolve an automatic umu entry point without invoking it. Explicit profile paths
/// are handled by the command builder and never replaced here.
pub fn discover_umu() -> Option<PathBuf> {
    let home = PathBuf::from(std::env::var_os("HOME").unwrap_or_default());
    let data = xdg_base("XDG_DATA_HOME", &home.join(".local/share"));
    umu_at(
        find_tool("umu-run"),
        &[
            data.join("lutris/runtime/umu"),
            home.join(".var/app/net.lutris.Lutris/data/lutris/runtime/umu"),
            PathBuf::from("/usr/local/share/umu"),
            PathBuf::from("/usr/share/umu"),
            PathBuf::from("/opt/umu"),
        ],
    )
}
fn umu_at(path_entry: Option<PathBuf>, directories: &[PathBuf]) -> Option<PathBuf> {
    path_entry.or_else(|| {
        directories
            .iter()
            .map(|dir| dir.join("umu-run"))
            .find(|path| is_executable(path))
    })
}

pub fn discover_tools() -> Vec<Tool> {
    let home = PathBuf::from(std::env::var_os("HOME").unwrap_or_default());
    let data = std::env::var_os("XDG_DATA_HOME")
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| home.join(".local/share"));
    let mut data_roots = vec![data];
    data_roots.extend(std::env::split_paths(
        &std::env::var_os("XDG_DATA_DIRS").unwrap_or_else(|| "/usr/local/share:/usr/share".into()),
    ));
    let mut roots = vec![
        home.join(".steam/root"),
        home.join(".steam/steam"),
        home.join(".var/app/com.valvesoftware.Steam/data/Steam"),
    ];
    for data in &data_roots {
        roots.push(data.join("Steam"));
        roots.push(data.join("steam"));
    }
    let mut locations = vec![];
    for data in &data_roots {
        locations.extend([
            data.join("lutris/runners/wine"),
            data.join("lutris/runners/proton"),
            data.join("umu/compatibilitytools"),
            data.join("umu/compatibilitytools.d"),
        ]);
    }
    locations.extend([
        home.join(".var/app/net.lutris.Lutris/data/lutris/runners/wine"),
        home.join(".var/app/net.lutris.Lutris/data/lutris/runners/proton"),
        home.join(".var/app/com.heroicgameslauncher.hgl/config/heroic/tools/proton"),
        xdg_base("XDG_CONFIG_HOME", &home.join(".config")).join("heroic/tools/proton"),
    ]);
    discover_at(&roots, &locations, find_tool("wine"))
}
fn xdg_base(key: &str, fallback: &Path) -> PathBuf {
    std::env::var_os(key)
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| fallback.to_owned())
}
/// Explicit roots keep filesystem discovery testable without changing process environment.
pub fn discover_at(
    steam_roots: &[PathBuf],
    extra_locations: &[PathBuf],
    wine: Option<PathBuf>,
) -> Vec<Tool> {
    let mut tools = vec![];
    let mut seen = HashSet::new();
    if let Some(path) = wine {
        add(
            &mut tools,
            &mut seen,
            "系统 Wine".into(),
            path,
            Runner::Wine,
        );
    }
    let mut locations = extra_locations.to_vec();
    let mut libraries = vec![];
    let mut roots_seen = HashSet::new();
    for root in steam_roots {
        let Ok(root) = fs::canonicalize(root) else {
            continue;
        };
        if !roots_seen.insert(root.clone()) {
            continue;
        }
        locations.push(root.join("compatibilitytools.d"));
        libraries.push(root.clone());
        for file in [
            root.join("steamapps/libraryfolders.vdf"),
            root.join("config/libraryfolders.vdf"),
        ] {
            if let Ok(contents) = fs::read_to_string(file) {
                libraries.extend(library_paths(&contents));
            }
        }
    }
    for library in libraries {
        locations.push(library.join("steamapps/common"));
        locations.push(library.join("compatibilitytools.d"));
    }
    let mut locations_seen = HashSet::new();
    for location in locations {
        let Ok(location) = fs::canonicalize(location) else {
            continue;
        };
        if !locations_seen.insert(location.clone()) {
            continue;
        }
        let Ok(entries) = fs::read_dir(location) else {
            continue;
        };
        for entry in entries.flatten() {
            let dir = entry.path();
            let name = entry.file_name().to_string_lossy().into_owned();
            if dir.join("proton").is_file() {
                add(&mut tools, &mut seen, name, dir, Runner::Proton);
            } else if is_executable(&dir.join("bin/wine")) {
                add(
                    &mut tools,
                    &mut seen,
                    name,
                    dir.join("bin/wine"),
                    Runner::Wine,
                );
            }
        }
    }
    // Lutris system imports use the first Wine; preserve PATH Wine priority.
    tools.sort_by(|a, b| {
        (b.name == "系统 Wine")
            .cmp(&(a.name == "系统 Wine"))
            .then_with(|| a.name.to_lowercase().cmp(&b.name.to_lowercase()))
            .then_with(|| a.path.cmp(&b.path))
    });
    tools
}
fn add(
    tools: &mut Vec<Tool>,
    seen: &mut HashSet<PathBuf>,
    name: String,
    path: PathBuf,
    runner: Runner,
) {
    if let Ok(canonical) = fs::canonicalize(&path)
        && seen.insert(canonical.clone())
    {
        tools.push(Tool {
            name,
            path: canonical,
            runner,
        });
    }
}
// Read just libraryfolders paths (modern blocks and legacy numeric pairs).
// VDF comments, quoted escapes and nesting matter: app IDs are not library paths.
fn library_paths(contents: &str) -> Vec<PathBuf> {
    let mut tokens = vec![];
    let mut chars = contents.chars().peekable();
    while let Some(c) = chars.next() {
        match c {
            c if c.is_whitespace() => {}
            '/' if chars.peek() == Some(&'/') => {
                for c in chars.by_ref() {
                    if c == '\n' {
                        break;
                    }
                }
            }
            '{' | '}' => tokens.push(c.to_string()),
            '"' => {
                let mut token = String::new();
                while let Some(c) = chars.next() {
                    if c == '"' {
                        break;
                    }
                    if c == '\\' {
                        if let Some(next) = chars.next() {
                            token.push(next);
                        }
                    } else {
                        token.push(c);
                    }
                }
                tokens.push(token);
            }
            _ => {
                let mut token = c.to_string();
                while chars
                    .peek()
                    .is_some_and(|c| !c.is_whitespace() && *c != '{' && *c != '}')
                {
                    token.push(chars.next().unwrap());
                }
                tokens.push(token);
            }
        }
    }
    let mut stack: Vec<String> = vec![];
    let mut paths = vec![];
    let mut i = 0;
    while i < tokens.len() {
        if tokens[i] == "}" {
            stack.pop();
            i += 1;
            continue;
        }
        if i + 1 >= tokens.len() {
            break;
        }
        let key = &tokens[i];
        let value = &tokens[i + 1];
        if value == "{" {
            stack.push(key.clone());
            i += 2;
            continue;
        }
        let in_libraries = stack
            .first()
            .is_some_and(|s| s.eq_ignore_ascii_case("libraryfolders"));
        let numeric = |s: &str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_digit());
        let modern = stack.len() == 2 && numeric(&stack[1]) && key.eq_ignore_ascii_case("path");
        let legacy = stack.len() == 1 && numeric(key);
        if in_libraries && (modern || legacy) {
            let path = PathBuf::from(value);
            if path.is_absolute() {
                paths.push(path);
            }
        }
        i += 2;
    }
    paths
}

#[cfg(test)]
mod umu_tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    #[test]
    fn automatic_umu_uses_lutris_runtime_and_preserves_path_priority() -> anyhow::Result<()> {
        let root = tempfile::tempdir()?;
        let runtime = root.path().join("lutris/runtime/umu");
        let system = root.path().join("share/umu");
        for dir in [&runtime, &system] {
            fs::create_dir_all(dir)?;
            fs::write(dir.join("umu-run"), "#!/bin/sh\nexit 99\n")?;
            fs::set_permissions(dir.join("umu-run"), fs::Permissions::from_mode(0o755))?;
        }
        let directories = [runtime.clone(), system.clone()];
        assert_eq!(umu_at(None, &directories), Some(runtime.join("umu-run")));
        assert_eq!(
            umu_at(Some(system.join("umu-run")), &directories),
            Some(system.join("umu-run"))
        );
        fs::set_permissions(runtime.join("umu-run"), fs::Permissions::from_mode(0o644))?;
        assert_eq!(umu_at(None, &directories), Some(system.join("umu-run")));
        fs::remove_file(system.join("umu-run"))?;
        assert_eq!(umu_at(None, &directories), None);
        Ok(())
    }
}
