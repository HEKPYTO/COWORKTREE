use std::ffi::CString;
use std::os::raw::{c_char, c_int};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};

extern "C" { fn clonefile(src: *const c_char, dst: *const c_char, flags: c_int) -> c_int; }
const CLONE_NOFOLLOW: c_int = 0x1;

fn clone_one(src: &Path, dst: &Path) {
    let s = CString::new(src.to_string_lossy().as_bytes()).unwrap();
    let d = CString::new(dst.to_string_lossy().as_bytes()).unwrap();
    let rc = unsafe { clonefile(s.as_ptr(), d.as_ptr(), CLONE_NOFOLLOW) };
    assert_eq!(rc, 0, "clonefile {:?} -> {}", src, rc);
}

fn collect(src: &Path, dst: &Path, dirs: &mut Vec<PathBuf>, files: &mut Vec<(PathBuf, PathBuf)>, links: &mut Vec<(String, PathBuf)>) {
    for e in std::fs::read_dir(src).unwrap() {
        let e = e.unwrap(); let p = e.path();
        let rel = p.strip_prefix(src).unwrap(); let d = dst.join(rel);
        let ft = std::fs::symlink_metadata(&p).unwrap().file_type();
        if ft.is_symlink() {
            links.push((std::fs::read_link(&p).unwrap().to_string_lossy().into_owned(), d));
        } else if ft.is_dir() {
            dirs.push(d.clone()); collect(&p, &dst.join(rel), dirs, files, links);
        } else if ft.is_file() {
            files.push((p, d));
        }
    }
}

fn sha1(data: &[u8]) -> [u8; 20] {
    let mut h: [u32; 5] = [0x67452301, 0xEFCDAB89, 0x98BADCFE, 0x10325476, 0xC3D2E1F0];
    let bitlen = (data.len() as u64) * 8;
    let mut msg = data.to_vec();
    msg.push(0x80);
    while msg.len() % 64 != 56 { msg.push(0); }
    msg.extend_from_slice(&bitlen.to_be_bytes());
    for chunk in msg.chunks_exact(64) {
        let mut w = [0u32; 80];
        for i in 0..16 { w[i] = u32::from_be_bytes([chunk[i*4], chunk[i*4+1], chunk[i*4+2], chunk[i*4+3]]); }
        for i in 16..80 { w[i] = (w[i-3] ^ w[i-8] ^ w[i-14] ^ w[i-16]).rotate_left(1); }
        let (mut a, mut b, mut c, mut d, mut e) = (h[0], h[1], h[2], h[3], h[4]);
        for i in 0..80 {
            let (f, k) = match i {
                0..=19 => ((b & c) | (!b & d), 0x5A827999u32),
                20..=39 => (b ^ c ^ d, 0x6ED9EBA1),
                40..=59 => ((b & c) | (b & d) | (c & d), 0x8EB44F91),
                _ => (b ^ c ^ d, 0xCA62C1D6),
            };
            let tmp = a.rotate_left(5).wrapping_add(f).wrapping_add(e).wrapping_add(k).wrapping_add(w[i]);
            e = d; d = c; c = b.rotate_left(30); b = a; a = tmp;
        }
        h[0]=h[0].wrapping_add(a); h[1]=h[1].wrapping_add(b); h[2]=h[2].wrapping_add(c); h[3]=h[3].wrapping_add(d); h[4]=h[4].wrapping_add(e);
    }
    let mut out = [0u8; 20];
    for i in 0..5 { out[i*4..i*4+4].copy_from_slice(&h[i].to_be_bytes()); }
    out
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let (mode, src) = (args[1].as_str(), PathBuf::from(&args[2]));
    let t0 = std::time::Instant::now();
    match mode {
        "dirclone" => { clone_one(&src, &PathBuf::from(&args[3])); println!("ok"); }
        "walkclone" => {
            let dst = PathBuf::from(&args[3]);
            let (mut dirs, mut files, mut links) = (vec![], vec![], vec![]);
            collect(&src, &dst, &mut dirs, &mut files, &mut links);
            for d in &dirs { std::fs::create_dir_all(d).unwrap(); }
            for (t, d) in &links { std::os::unix::fs::symlink(t, d).unwrap(); }
            let idx = AtomicUsize::new(0);
            std::thread::scope(|s| {
                for _ in 0..8 {
                    let idx = &idx; let files = &files;
                    s.spawn(move || loop {
                        let i = idx.fetch_add(1, Ordering::Relaxed);
                        if i >= files.len() { break; }
                        clone_one(&files[i].0, &files[i].1);
                    });
                }
            });
            println!("files {}", files.len());
        }
        "hash" => {
            let (mut dirs, mut files, mut links) = (vec![], vec![], vec![]);
            collect(&src, &src, &mut dirs, &mut files, &mut links);
            let idx = AtomicUsize::new(0); let total = AtomicUsize::new(0);
            std::thread::scope(|s| {
                for _ in 0..8 {
                    let idx = &idx; let total = &total; let files = &files;
                    s.spawn(move || loop {
                        let i = idx.fetch_add(1, Ordering::Relaxed);
                        if i >= files.len() { break; }
                        let data = std::fs::read(&files[i].0).unwrap();
                        let mut blob = format!("blob {}\0", data.len()).into_bytes();
                        blob.extend_from_slice(&data);
                        total.fetch_add(sha1(&blob)[0] as usize, Ordering::Relaxed);
                    });
                }
            });
            println!("files {} sum {}", files.len(), total.load(Ordering::Relaxed));
        }
        _ => panic!("bad mode"),
    }
    println!("elapsed_ms={}", t0.elapsed().as_millis());
}
