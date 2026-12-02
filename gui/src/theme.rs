//! Appearance preference is local to the GUI, independent of updater/game settings.
use gpui::WindowAppearance;
use std::{io, path::PathBuf};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Mode {
    Light,
    Dark,
    #[default]
    Auto,
}
impl Mode {
    fn stored(self) -> &'static str {
        match self {
            Self::Light => "light",
            Self::Dark => "dark",
            Self::Auto => "auto",
        }
    }
}
#[derive(Default)]
pub struct Theme {
    pub mode: Mode,
    pub system_dark: bool,
    preference: PathBuf,
}
impl Theme {
    pub fn load(appearance: WindowAppearance) -> Self {
        let config = std::env::var_os("XDG_CONFIG_HOME")
            .filter(|p| !p.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| {
                PathBuf::from(std::env::var_os("HOME").unwrap_or_default()).join(".config")
            });
        let mut theme = Self::at(config.join("hoyo-updater/appearance"));
        theme.observe(appearance);
        theme
    }
    fn at(preference: PathBuf) -> Self {
        let mode = match std::fs::read_to_string(&preference)
            .unwrap_or_default()
            .trim()
        {
            "light" => Mode::Light,
            "dark" => Mode::Dark,
            _ => Mode::Auto,
        };
        Self {
            mode,
            preference,
            system_dark: false,
        }
    }
    pub fn observe(&mut self, appearance: WindowAppearance) {
        self.system_dark = matches!(
            appearance,
            WindowAppearance::Dark | WindowAppearance::VibrantDark
        );
    }
    pub fn select(&mut self, next: Mode) -> io::Result<()> {
        if let Some(parent) = self.preference.parent() {
            std::fs::create_dir_all(parent)?;
        }
        std::fs::write(&self.preference, next.stored())?;
        self.mode = next;
        Ok(())
    }
    pub fn is_light(&self) -> bool {
        self.mode == Mode::Light || (self.mode == Mode::Auto && !self.system_dark)
    }
    // Keep the existing dark swatches byte-for-byte; provide corresponding light roles.
    pub fn color(&self, dark: u32) -> u32 {
        if !self.is_light() {
            return dark;
        }
        match dark {
            0x0c1220 => 0xf5f7fb,            // page + banner masks/gradient
            0x1c2a40 => 0xe8eef7,            // gradient light end
            0x30405a => 0xdde5ef,            // large panel outline
            0x111b2b => 0xc9d6e8,            // sidebar: distinct blue-gray against the light page
            0x162234 => 0xffffff,            // surfaces
            0x22374a => 0xd5e7ee,            // selected game
            0x172e34 => 0xe3f4ee,            // update / install
            0x231e37 => 0xeee8fa,            // predownload
            0x343045 => 0xeee8fa,            // confirmation
            0x173b34 => 0xd9f2e7,            // completed
            0x263243 => 0xe1e7ef,            // disabled control
            0x29364b => 0xdce3ec,            // progress track
            0xe5edf7 => 0x1d2939,            // primary text
            0xc0cad9 => 0x394a60,            // body text
            0x92a6bb | 0x9aabba => 0x53657b, // secondary text
            0x8996a8 => 0x617186,            // disabled text
            0x79e2cf => 0x086d5b,            // teal foreground
            0xb6a0ff => 0x6943b4,            // violet foreground
            0x2b615d => 0x9bcabd,            // update border
            0x514276 => 0xc3b1e3,            // predownload border
            _ => dark,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn manual_mode_overrides_system_and_auto_follows_live_changes() {
        let mut theme = Theme::default();
        theme.observe(WindowAppearance::Light);
        assert!(theme.is_light());
        theme.observe(WindowAppearance::Dark);
        assert!(!theme.is_light());
        theme.mode = Mode::Light;
        assert!(theme.is_light());
        theme.mode = Mode::Dark;
        theme.observe(WindowAppearance::VibrantLight);
        assert!(!theme.is_light());
        assert_eq!(theme.color(0x0c1220), 0x0c1220);
        theme.mode = Mode::Auto;
        assert_eq!(theme.color(0x0c1220), 0xf5f7fb);
    }
    #[test]
    fn popup_selection_persists_selected_mode_across_restart() {
        let dir = std::env::temp_dir().join(format!("hoyo-theme-{}", std::process::id()));
        let path = dir.join("appearance");
        let mut theme = Theme::at(path.clone());
        assert_eq!(theme.mode, Mode::Auto);
        for expected in [Mode::Light, Mode::Dark, Mode::Auto] {
            theme.select(expected).unwrap();
            assert_eq!(theme.mode, expected);
            assert_eq!(Theme::at(path.clone()).mode, expected);
        }
        std::fs::remove_dir_all(dir).unwrap();
    }
}
