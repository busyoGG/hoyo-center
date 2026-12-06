use std::{
    ffi::c_void,
    panic::{catch_unwind, AssertUnwindSafe},
    slice,
};
// Research ABI only; the caller owns valid nonoverlapping input/output buffers.
#[no_mangle]
pub unsafe extern "C" fn Ooz_Decompress(
    src: *const u8,
    len: i32,
    dst: *mut u8,
    size: usize,
    _: i32,
    _: i32,
    _: i32,
    _: *mut u8,
    _: usize,
    _: *mut c_void,
    _: *mut c_void,
    _: *mut c_void,
    _: usize,
    _: i32,
) -> i32 {
    if src.is_null() || dst.is_null() || len <= 0 || size == 0 || size > i32::MAX as usize {
        return -1;
    }
    match catch_unwind(AssertUnwindSafe(|| {
        let input = slice::from_raw_parts(src, len as usize);
        let output = slice::from_raw_parts_mut(dst, size);
        oozextract::Extractor::new().read_from_slice(input, output)
    })) {
        Ok(Ok(n)) if n == size => n as i32,
        _ => -1,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    unsafe fn decode(src: *const u8, len: i32, dst: *mut u8, size: usize) -> i32 {
        Ooz_Decompress(
            src,
            len,
            dst,
            size,
            0,
            0,
            0,
            std::ptr::null_mut(),
            0,
            std::ptr::null_mut(),
            std::ptr::null_mut(),
            std::ptr::null_mut(),
            0,
            0,
        )
    }
    #[test]
    fn rejects_invalid_inputs_and_malformed_stream() {
        unsafe {
            let mut output = [0u8; 64];
            let input = [0u8; 16];
            assert_eq!(decode(std::ptr::null(), 16, output.as_mut_ptr(), 64), -1);
            assert_eq!(decode(input.as_ptr(), -1, output.as_mut_ptr(), 64), -1);
            assert_eq!(decode(input.as_ptr(), 16, std::ptr::null_mut(), 64), -1);
            assert_eq!(decode(input.as_ptr(), 16, output.as_mut_ptr(), 0), -1);
            assert_eq!(decode(input.as_ptr(), 16, output.as_mut_ptr(), 64), -1);
        }
    }
}
