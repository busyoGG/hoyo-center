//! Resolve the desktop UI family through fontconfig, including user aliases.
use gpui::SharedString;
use std::{path::PathBuf, process::Command, sync::OnceLock};

pub fn family() -> SharedString {
    static FONT: OnceLock<SharedString> = OnceLock::new();
    FONT.get_or_init(detect).clone()
}
fn detect() -> SharedString {
    let config = std::env::var_os("XDG_CONFIG_HOME")
        .map(PathBuf::from)
        .unwrap_or_else(|| {
            PathBuf::from(std::env::var_os("HOME").unwrap_or_default()).join(".config")
        });
    let desktop = std::env::var("XDG_CURRENT_DESKTOP")
        .unwrap_or_default()
        .to_lowercase();
    let kde = || {
        std::fs::read_to_string(config.join("kdeglobals"))
            .ok()
            .and_then(|s| setting(&s, "General", "font"))
    };
    let gtk = || {
        ["gtk-4.0/settings.ini", "gtk-3.0/settings.ini"]
            .iter()
            .find_map(|p| {
                std::fs::read_to_string(config.join(p))
                    .ok()
                    .and_then(|s| setting(&s, "Settings", "gtk-font-name"))
            })
    };
    let gnome = || {
        Command::new("gsettings")
            .args(["get", "org.gnome.desktop.interface", "font-name"])
            .output()
            .ok()
            .filter(|o| o.status.success())
            .and_then(|o| String::from_utf8(o.stdout).ok())
            .map(|s| s.trim().trim_matches('\'').to_string())
            .filter(|s| !s.is_empty())
    };
    let description = if desktop.contains("kde") {
        kde().or_else(gtk).or_else(gnome)
    } else if desktop.contains("gnome") {
        gnome().or_else(gtk).or_else(kde)
    } else {
        gtk().or_else(gnome).or_else(kde)
    };
    let family = description
        .as_deref()
        .map(family_from_description)
        .unwrap_or_else(|| "sans-serif".into());
    Command::new("fc-match")
        .args(["-f", "%{family[0]}", &family])
        .output()
        .ok()
        .filter(|o| o.status.success())
        .and_then(|o| String::from_utf8(o.stdout).ok())
        .filter(|s| !s.trim().is_empty())
        .map(|s| s.trim().to_string())
        .unwrap_or(family)
        .into()
}
fn setting(s: &str, section: &str, key: &str) -> Option<String> {
    let mut active = false;
    for line in s.lines().map(str::trim) {
        if line.starts_with('[') {
            active = line == format!("[{section}]");
        } else if active
            && let Some((k, v)) = line.split_once('=')
            && k.trim() == key
        {
            return Some(v.trim().to_string());
        }
    }
    None
}
fn family_from_description(s: &str) -> String {
    // KDE serializes QFont fields after a comma; GTK/Pango appends the point size.
    let mut parts = s
        .split(',')
        .next()
        .unwrap_or(s)
        .split_whitespace()
        .collect::<Vec<_>>();
    if parts.last().is_some_and(|s| s.parse::<f32>().is_ok()) {
        parts.pop();
    }
    let name = parts.join(" ");
    if matches!(
        name.to_lowercase().as_str(),
        "sans" | "sans serif" | "sans-serif"
    ) {
        "sans-serif".into()
    } else {
        name
    }
}
