use std::ffi::{c_char, CStr};
use std::panic::{catch_unwind, AssertUnwindSafe};

use df::tract::{DfParams, DfTract, ReduceMask, RuntimeParams};
use ndarray::{ArrayView2, ArrayViewMut2};

pub struct State {
    model: DfTract,
    input: Vec<f32>,
    output: Vec<f32>,
}

#[no_mangle]
pub unsafe extern "system" fn senja_df_create(path: *const c_char) -> *mut State {
    if path.is_null() { return std::ptr::null_mut() }
    let result = catch_unwind(AssertUnwindSafe(|| {
        let path = CStr::from_ptr(path).to_str().ok()?;
        let params = DfParams::new(path.into()).ok()?;
        let runtime = RuntimeParams::default_with_ch(1)
            .with_atten_lim(70.0)
            .with_thresholds(-15.0, 35.0, 35.0)
            .with_mask_reduce(ReduceMask::MEAN);
        let model = DfTract::new(params, &runtime).ok()?;
        let frame = model.hop_size;
        Some(Box::into_raw(Box::new(State { model, input: vec![0.; frame], output: vec![0.; frame] })))
    }));
    result.ok().flatten().unwrap_or(std::ptr::null_mut())
}

#[no_mangle]
pub unsafe extern "system" fn senja_df_frame_length(state: *const State) -> usize {
    state.as_ref().map_or(0, |s| s.input.len())
}

#[no_mangle]
pub unsafe extern "system" fn senja_df_set_strength(state: *mut State, strength: usize) -> i32 {
    let Some(state) = state.as_mut() else { return -1 };
    if strength > 100 { return -1 }
    catch_unwind(AssertUnwindSafe(|| {
        let atten = 45.0 + (strength as f32 / 100.0) * 33.0;
        state.model.set_atten_lim(atten);
        0
    })).unwrap_or(-1)
}

#[no_mangle]
pub unsafe extern "system" fn senja_df_process(state: *mut State, pcm: *mut i16, len: usize) -> i32 {
    let Some(state) = state.as_mut() else { return -1 };
    if pcm.is_null() || len != state.input.len() { return -1 }
    catch_unwind(AssertUnwindSafe(|| {
        let samples = std::slice::from_raw_parts_mut(pcm, len);
        for (out, &sample) in state.input.iter_mut().zip(samples.iter()) { *out = sample as f32 / 32768.0 }
        let input = ArrayView2::from_shape((1, len), &state.input).unwrap();
        let output = ArrayViewMut2::from_shape((1, len), &mut state.output).unwrap();
        if state.model.process(input, output).is_err() { return -1 }
        for (sample, &out) in samples.iter_mut().zip(state.output.iter()) {
            *sample = (out.clamp(-1., 1.) * 32767.).round() as i16;
        }
        0
    })).unwrap_or(-1)
}

#[no_mangle]
pub unsafe extern "system" fn senja_df_destroy(state: *mut State) {
    if !state.is_null() { drop(Box::from_raw(state)) }
}
