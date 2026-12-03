use anyhow::{Result, bail};
use rustix::fs::{Mode, OFlags, mkdirat, open, openat, renameat};
use std::{
    fs::{self, File},
    io::Write,
    os::fd::{AsFd, OwnedFd},
    path::{Component, Path},
};
pub fn relative(p: &Path) -> Result<()> {
    if p.as_os_str().is_empty() || p.components().any(|c| !matches!(c, Component::Normal(_))) {
        bail!("清单路径不安全: {}", p.display())
    }
    Ok(())
}
pub struct Directory {
    fd: OwnedFd,
}
impl Directory {
    pub fn open(p: &Path) -> Result<Self> {
        let p = if p.is_absolute() {
            p.to_path_buf()
        } else {
            std::env::current_dir()?.join(p)
        };
        let mut fd = open(
            "/",
            OFlags::RDONLY | OFlags::DIRECTORY | OFlags::CLOEXEC,
            Mode::empty(),
        )?;
        for part in p.components().skip(1) {
            if !matches!(part, Component::Normal(_)) {
                bail!("目录路径不安全")
            }
            fd = openat(
                &fd,
                part.as_os_str(),
                OFlags::RDONLY | OFlags::DIRECTORY | OFlags::NOFOLLOW | OFlags::CLOEXEC,
                Mode::empty(),
            )?;
        }
        Ok(Self { fd })
    }
    fn parent(&self, p: &Path, create: bool) -> Result<(OwnedFd, std::ffi::OsString)> {
        relative(p)?;
        let mut fd = rustix::io::dup(self.fd.as_fd())?;
        let comps: Vec<_> = p.components().collect();
        for c in &comps[..comps.len() - 1] {
            let name = c.as_os_str();
            if create {
                match mkdirat(&fd, name, Mode::from_raw_mode(0o755)) {
                    Ok(()) | Err(rustix::io::Errno::EXIST) => {}
                    Err(e) => return Err(e.into()),
                }
            }
            fd = openat(
                &fd,
                name,
                OFlags::RDONLY | OFlags::DIRECTORY | OFlags::NOFOLLOW | OFlags::CLOEXEC,
                Mode::empty(),
            )?;
        }
        Ok((fd, comps.last().unwrap().as_os_str().into()))
    }
    pub fn mkdir(&self, p: &Path) -> Result<()> {
        let (fd, leaf) = self.parent(p, true)?;
        match mkdirat(&fd, &leaf, Mode::from_raw_mode(0o755)) {
            Ok(()) | Err(rustix::io::Errno::EXIST) => {}
            Err(e) => return Err(e.into()),
        }
        openat(
            &fd,
            &leaf,
            OFlags::RDONLY | OFlags::DIRECTORY | OFlags::NOFOLLOW,
            Mode::empty(),
        )?;
        Ok(())
    }
    pub fn stage(&self, p: &Path) -> Result<StagedFile> {
        let (parent, leaf) = self.parent(p, true)?;
        if let Ok(s) = rustix::fs::statat(&parent, &leaf, rustix::fs::AtFlags::SYMLINK_NOFOLLOW)
            && rustix::fs::FileType::from_raw_mode(s.st_mode) != rustix::fs::FileType::RegularFile
        {
            bail!("目标不是普通文件，拒绝覆盖")
        }
        let temp = format!(".hoyo-{}", uuid::Uuid::new_v4());
        let file = openat(
            &parent,
            &temp,
            OFlags::RDWR | OFlags::CREATE | OFlags::EXCL | OFlags::NOFOLLOW,
            Mode::from_raw_mode(0o644),
        )?
        .into();
        Ok(StagedFile {
            file,
            parent,
            leaf,
            temp,
            committed: false,
        })
    }
    pub fn publish(&self, source: &Path, target: &Path) -> Result<()> {
        let (src_fd, src) = self.parent(source, false)?;
        let (dst_fd, dst) = self.parent(target, false)?;
        rustix::fs::renameat_with(
            &src_fd,
            src,
            &dst_fd,
            dst,
            rustix::fs::RenameFlags::NOREPLACE,
        )?;
        rustix::fs::fsync(&src_fd)?;
        rustix::fs::fsync(&dst_fd)?;
        Ok(())
    }
    pub fn remove_file(&self, p: &Path) -> Result<()> {
        let (fd, leaf) = self.parent(p, false)?;
        rustix::fs::unlinkat(&fd, leaf, rustix::fs::AtFlags::empty())?;
        Ok(())
    }
    pub fn remove_empty(&self, p: &Path) -> Result<()> {
        let (fd, leaf) = self.parent(p, false)?;
        rustix::fs::unlinkat(&fd, leaf, rustix::fs::AtFlags::REMOVEDIR)?;
        rustix::fs::fsync(fd)?;
        Ok(())
    }
    pub fn read(&self, p: &Path) -> Result<File> {
        let (fd, leaf) = self.parent(p, false)?;
        Ok(openat(
            fd,
            leaf,
            OFlags::RDONLY | OFlags::NOFOLLOW | OFlags::CLOEXEC,
            Mode::empty(),
        )?
        .into())
    }
    pub fn replace(&self, p: &Path, bytes: &[u8]) -> Result<()> {
        self.write(p, |f| {
            f.write_all(bytes)?;
            Ok(())
        })
    }
    pub fn write(&self, p: &Path, writer: impl FnOnce(&mut File) -> Result<()>) -> Result<()> {
        let (fd, leaf) = self.parent(p, true)?;
        if let Ok(stat) = rustix::fs::statat(&fd, &leaf, rustix::fs::AtFlags::SYMLINK_NOFOLLOW)
            && rustix::fs::FileType::from_raw_mode(stat.st_mode) == rustix::fs::FileType::Symlink
        {
            bail!("目标文件是符号链接，拒绝写入")
        }
        let temp = format!(".hoyo-{}", uuid::Uuid::new_v4());
        let mut out: File = openat(
            &fd,
            &temp,
            OFlags::WRONLY | OFlags::CREATE | OFlags::EXCL | OFlags::NOFOLLOW,
            Mode::from_raw_mode(0o644),
        )?
        .into();
        let result = (|| {
            writer(&mut out)?;
            out.sync_all()?;
            renameat(&fd, &temp, &fd, &leaf)?;
            rustix::fs::fsync(&fd)?;
            Ok(())
        })();
        if result.is_err() {
            let _ = rustix::fs::unlinkat(&fd, &temp, rustix::fs::AtFlags::empty());
        }
        result
    }
}
pub struct StagedFile {
    pub file: File,
    parent: OwnedFd,
    leaf: std::ffi::OsString,
    temp: String,
    committed: bool,
}
impl StagedFile {
    pub fn commit(mut self) -> Result<()> {
        self.file.sync_all()?;
        renameat(&self.parent, &self.temp, &self.parent, &self.leaf)?;
        rustix::fs::fsync(&self.parent)?;
        self.committed = true;
        Ok(())
    }
}
impl Drop for StagedFile {
    fn drop(&mut self) {
        if !self.committed {
            let _ = rustix::fs::unlinkat(&self.parent, &self.temp, rustix::fs::AtFlags::empty());
        }
    }
}
pub fn atomic_json(p: &Path, v: &serde_json::Value) -> Result<()> {
    let parent = p.parent().ok_or_else(|| anyhow::anyhow!("路径无父目录"))?;
    fs::create_dir_all(parent)?;
    Directory::open(parent)?.replace(
        Path::new(
            p.file_name()
                .ok_or_else(|| anyhow::anyhow!("路径无文件名"))?,
        ),
        &serde_json::to_vec(v)?,
    )
}
pub fn free_space(path: &Path) -> Result<u64> {
    let s = rustix::fs::statvfs(path)?;
    Ok(s.f_bavail * s.f_frsize)
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn rejects_links_and_preserves_original() {
        let t = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        std::os::unix::fs::symlink(outside.path(), t.path().join("escape")).unwrap();
        let d = Directory::open(t.path()).unwrap();
        assert!(d.replace(Path::new("escape/file"), b"bad").is_err());
        assert!(!outside.path().join("file").exists());
        d.replace(Path::new("safe/file"), b"original").unwrap();
        assert!(
            d.write(Path::new("safe/file"), |f| {
                f.write_all(b"bad")?;
                bail!("failed")
            })
            .is_err()
        );
        assert_eq!(fs::read(t.path().join("safe/file")).unwrap(), b"original");
    }
}
