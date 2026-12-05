# ZZZ root-signature static research (incomplete)

Read-only disassembly of UnityPlayer.dll. No DLL loading, game launch or additional Wine/GPU task.

SHA-256: 42122045d7dc0ac94eb724606fef6dc466fbe5d3ad6c9ee2f7ff2abef7f4abdd

D3D12SerializeRootSignature pointer: 0x181fee620, assigned at 0x1805be54f. Candidate references: 0x180588f23, 0x1805b4e65, 0x1805b6a1a, 0x1805e9cee. Multiple construction paths exist; do not generalize one to all shaders.

Path 0x1805b4860 assembles descriptor ranges/root parameters and serializes version 1 at 0x1805b4e7d. Caller 0x1805aef4a receives 52 bytes copied by 0x180552070 from descriptor offsets 0x1dc through 0x20f. Descriptor population at 0x180550930 jumps to 0x180550790, decoding compressed hexadecimal text into a 0x620-byte structure: nonzero bytes emitted directly, 00 followed by a zero-run count.

Still missing: text provenance in resources, stage mapping, applicable branches and runtime PSO state. This is NOT complete root-signature recovery or usable D3D12 prewarming. No guessed PSO values.

Evidence in ~/.local/state/hoyo-center/shader-research/: root-signature-static-evidence.json, root-signature-serializer-refs.json, root-signature-repro-audit.json and associated .asm files.

Reproduce candidates with tools/shader-probe/stages/audit_pe_references.py, DLL path, --string D3D12SerializeRootSignature --string CreateRootSignature --address 0x181fee620. Dependency-free byte-pattern candidates are not control-flow proof. Four synthetic PE tests cover signed displacements, non-RIP/non-code exclusions, truncation/wrong machine, unchanged input. Capstone is only unpacked in the independent research directory, not distributed or installed system-wide.

BH3 entered strict round 2; unpublished. Snapshot bh3-round2-snapshot-20261205-030906 preserves log hashes but mixes round-1/round-2 batches, not a pure round-2 aggregate. Observed logs still include main and auxiliary cache misses. Zero-miss publication requirement unchanged.

## Path classification and payload boundary

Path 0x1805e9ae0 (serializer call 0x1805e9d21) is DXR. Error pointers 0x181c46080/0x181c460d0 resolve to D3D12RayTracingRootSignature.cpp and CreateRootSignature (ray tracing). It cannot establish ordinary graphics/compute root signatures. This callback is registered at 0x1805a516b; its request function appears as a vtable pointer at file offset 0x1c3e680. Direct-call-only search misses it.

BlitAdd sample D3D12 segment decompresses to 5884 bytes, containing two 12-byte-indexed entries. Their declared payloads each contain exactly 6 wrapper bytes plus a valid container: vertex 010002000000, pixel 010101010000. Semantics remain unproven. No compressed-hex descriptor text found in this sample. New audit_unity_programs.py preserves wrappers and explicit payload bounds without magic-search fallback; it emits complete_root_signature=false and complete_pso=false. Four new tests; 30 total stage Python tests pass. Independent evidence: root-signature-program-wrappers.json and root-signature-path4-tail.asm.

## Callback-aware constructor lookup

The ordinary constructor also has an address-taken use at 0x1805a5277, inside request function 0x1805a5260. This request function appears as an absolute pointer at VA 0x181c3fe70. Its cache dispatch at 0x1805a52cf passes the constructor as a callback. Therefore the earlier single direct caller is not the only route; the compressed-text route is not established as the ordinary-resource path. Input provenance for this callback remains unresolved.

The PE audit now records relative CALL/JMP candidates and non-executable absolute function pointers, in addition to RIP references. New synthetic callback test passes (31 total stage tests). These remain candidate references, not execution proof. Evidence: root-signature-callback-call-audit.json and root-signature-main-key-request.asm.

## Root-key provenance: explicit packed-descriptor offset

Static follow-up of direct caller 0x1805aef4a: helper 0x180550930 jumps to 0x180550790, which decodes uppercase hex plus zero-run records into a 0x620-byte structure. Helper 0x180552070 subsequently copies exactly 52 bytes from that structure at offset 0x1dc to the constructor key: three 16-byte loads at 0x1dc/0x1ec/0x1fc and one 4-byte load at 0x20c. This establishes a byte-level source for the key on this direct path; it does NOT prove the packed description is present in any extracted game program. The callback route's upstream key generation remains unresolved. No root-signature semantic field names inferred from offset similarity. Evidence: root-signature-key-fill.asm, root-signature-descriptor-unpack.asm. No DLL execution.

## Constructor field semantics from descriptor writes

Read constructor 0x1805b4860 through 0x1805b4dc1 without execution. A six-entry visibility table at 0x181c41720 is (1,5,4,2,3,0), corresponding to D3D12 VS, PS, GS, HS, DS, ALL visibility values. Loop 0x1805b4bb0..0x1805b4dbb iterates these six slots. Key offsets 0x18+i and 0x1e+i become descriptor ranges with explicit range types 0 (SRV) and 2 (CBV) at 0x1805b4bef/0x1805b4c31; 0x24+i becomes type 3 (SAMPLER) at 0x1805b4c94. The first pair shares one descriptor table, samplers use their own table. Six uint32 fields at key+4*i are scanned bit-by-bit to create additional SRV ranges with explicit register spaces; exact resource-level provenance and all flags remain unproven. The branch at key+0x30 bit 6 overrides visibility to ALL; bit 7 selects visibility value 7 on slot zero. Avoid assigning resource-binding semantics beyond these explicit enum writes.

This maps fields to actual D3D12 structures on one constructor path, but does NOT recover actual per-game keys. It is not a complete root-signature adapter, and no PSO is synthesized. Evidence assembly files: root-signature-main-constructor-head.asm and root-signature-main-constructor-tables.asm. BH3 second-round observation in parallel: 9,472/13,468, still unpublished.

## Packed-input path exclusion and virtual-dispatch limitation

Read-only scan of UnityPlayer.dll uppercase-hex strings of at least 32 characters found no string whose zero-run decoding yields exactly 0x620 bytes. This only excludes this literal-storage pattern in this DLL, not runtime-generated or external descriptors. Explicit direct-call candidate search for 0x180552070 finds only 0x1805aef40; it does not establish coverage of indirect callers.

The absolute callback request pointer 0x181c3fe70 lies in a long contiguous function-pointer region; contiguous pointers alone cannot identify the vtable start. Nearby thunk 0x1805a5240 dispatches through offset 0xdf0 to an adjacent routine, not proof that subtracting 0xdf0 from our request pointer gives its vtable base. A tentative subtraction produced a code pointer rather than a valid RTTI CompleteObjectLocator; discard that inference, do not assign a class/type name. Callback input provenance remains unresolved. Evidence: root-key-fill-callers.json, root-signature-adjacent-request.asm. No execution or game/cache modification.

## Constructor-confirmed virtual dispatch table

Following the adjacent wrapper 0x1805a52e0 (jump [vptr+0xde8]) yields three ff90/de8 indirect-call candidates: 0x1805970d8, 0x1805a503d, 0x1805ac3d0. This suggests table base 0x181c3fe70-0xde8=0x181c3f088. Unlike the earlier rejected 0xdf0 subtraction, this base now has independent evidence: instructions 0x18058eed9/0x18058eee2 load its address and store it into object offset zero, and 0x180592011/0x18059201b do the same. Thus an object-installed dispatch table exists at this address, with the ordinary request function at slot 0xde8. No RTTI/class name is assigned. Indirect call receiver identity and upstream key population still require dataflow verification; the three candidates are not automatically proved calls to this implementation.

Evidence: root-table-base-candidates.json, root-table-base-constructor.asm, root-key-virtual-caller.asm. Static only; no DLL execution, cache writes or GPU process. This does not recover a complete root signature/PSO.

## Descriptor owner offset traced through a virtual consumer

Function 0x180597080 preserves its input descriptor pointer in RBX, checks input+8, and on the nonzero-check fallthrough passes input+0x9c as RDX to [receiver-vptr+0xde8] at 0x1805970d8. Receiver comes from the first pointer in its RCX argument. This establishes the request-key substructure offset on this branch, but not its resource provenance. 0x1805a4ff0 separately forwards its R8 key argument to the same slot. Candidate direct callers of 0x180597080 are saved in root-key-consumer-callers.json; disassembly confirms 0x1805a554a passes a record returned by 0x1805a2db0 (lookup/creation), not a raw extracted Shader object. Next source to trace: initialization of that record's +0x9c key, not resource bytes at the same offset.

PE exception-directory entries were used to locate code ranges; an initial whole-.pdata scan produced bogus ranges because section data is not wholly the exception directory. Corrected to optional-header exception RVA/size, and decoded instructions independently. Evidence: root-key-owner-offset.asm, root-key-owner-lookup.asm. No resource/key semantic assignment is inferred from offset coincidence; root signature and PSO remain incomplete.

## Owner-record creation confirms key-copy boundary

Creation path 0x1805a2db0 allocates 0x518 bytes and invokes 0x18058ec70; at 0x1805a2f84/0x1805a2f96/0x1805a2f9d/0x1805a2fa4 it copies three 16-byte values plus a uint32 into record offsets 0x9c..0xcf, matching the consumer's 52-byte key. The key is staged from the caller-supplied R8 structure; it is not read from the extracted Shader object here. The owner lookup 0x1805a5300 receives its R8 unchanged through a conditional tail wrapper 0x1805a4f50, which itself is a virtual implementation. Another request path 0x1805ac260 forwards its R9 to the root request when the alternate manager branch is disabled. This narrows the remaining problem to key producers upstream of the virtual interface, rather than the record allocator.

No actual resource-to-key mapping yet; no root-signature synthesis or D3D12 prewarm success. Evidence: root-owner-create.asm, root-key-owner-upstream.json. BH3 round two remains unpublished at 10,912/13,468 checked. No Wine, GPU probe or game launched.

## Cross-interface upstream caller found

The confirmed table slots map 0xe40->0x1805ac4e0, 0xe48->0x1805ac260, 0xe50->0x1805a4f50, 0xe58->0x1805aa650. No direct ff /2 or /4 +0xe50 candidate found in executable sections; absence is not proof of no caller. Instead followed concrete 0xe48 use: at 0x18055d00a the caller passes R8=RBX+0x38 and R9=RBX (RDX is an output/result stack buffer). The 0x1805ac260 implementation forwards that R9 as its root key in the fallback branch at 0x1805ac3c2. Thus this path's root-key owner is the caller's RBX object itself, not the +0x38 payload. This separates the payload and key arguments; next trace RBX construction at the encompassing 0x18055... function. No semantic interpretation of RBX fields yet. Evidence: root-key-slot-e48-caller.asm. Static only, no real PSO generated. BH3 second-round checked 11,104/13,468, unpublished.

## Upstream object's preparation is not the root-key producer

Consumer entry 0x18055ce20 preserves incoming RDX as RBX, calls 0x180585e50 with that same object, then invokes the previously identified slot using RBX and RBX+0x38. Static inspection through the full return of 0x180585e50 shows it updates other object fields (+0x78 onward, +0x98, +0xc8); it does NOT write the first 52-byte root-key region. Its +0xe0 stage-pointer array and referenced program objects therefore must not be mistaken for direct root-key generation. Root-key bytes pre-exist entry to this helper. The caller 0x180559d60 likewise forwards its incoming RDX object; additional callers in root-key-object-prepare-refs.json remain to inspect. Evidence: root-key-object-upstream.asm and root-key-object-prepare.asm. No key values reconstructed or PSO generated. BH3 strict second-round progress 11,200/13,468, unpublished.

## Device-state owner identified at +0x4610

Concrete callers 0x18059a8c5 and 0x18059c8d3 both pass device+0x4610 as the RDX object to 0x18055ce20; 0x18059643e also forwards this region. At 0x18059ae3f the engine copies a larger region beginning at this address into a temporary descriptor before clearing its key byte bit 7. Therefore the next provenance search is writes to device+0x4610 or derived addresses, not the previously excluded preparation helper. A direct displacement scan of first-key fields found many immediate-value false positives; raw byte matches are retained only as candidates (root-key-device-field-candidates.json), not claimed stores. Existing code at 0x18059d394 explicitly sets bit 7 at region+0x30; this proves at least one key flag is adjusted for a runtime path, so one universal static key cannot be assumed.

No root signatures/PSOs synthesized, no game/GPU task launched. Existing coverage claims unchanged.

## Decoded direct-field scan: producers remain indirect

Used the independently unpacked Capstone reader (not installed/distributed) to decode the nearby renderer region 0x180589000..0x1805bf000 and inspect memory operands at +0x4610..+0x4640 with access flags. This finds only take-address/read operations and the previously confirmed flag OR/AND writes; no direct base-array store is identified in this region. A broader linear-disassembly candidate pass is retained as root-key-full-disassembly-candidates.json; it includes stack offsets, substring matches and possible decoding through non-code, so it is NOT proof that no producer exists. Actual field producers may use derived pointers, inlined substructure operations, or code outside this region. Do not turn the failed direct-displacement search into a claim that the data is immutable or absent. Next concrete alternative: inspect initialization/setter functions receiving the device's embedded descriptor pointer.

Evidence: root-key-field-instructions.json and root-key-substructure-candidates.json. No DLL execution or new GPU task.

## Shared descriptor reset identified; not actual binding values

Function 0x180582e70 zeros qwords at descriptor+0,+8,+0x10,+0x18,+0x20,+0x28 and a uint32 at +0x30, then initializes other fields. It is called on multiple descriptor instances: e.g. 0x18055e442 uses object+0x1d0 and 0x18059da7f uses a stack descriptor. These are actual root-key-shaped initialization stores, not direct device+0x4610 displacement stores. They confirm initialization is expressed through shared substructure helpers. This does NOT establish that a zero key is valid for any extracted shader, nor provide post-reset bindings. Descriptor reset caller candidates recorded in root-descriptor-reset-callers.json; evidence root-descriptor-reset.asm. Device base constructor also initializes embedded structures at +0x2be8, but offset arithmetic alone is not sufficient to assign its later subobject calls to the root-key region (volatile register state must be checked).

Next: follow descriptor setter helpers after reset and validate their inputs against actual program bindings. No root signature or PSO generated. BH3 checked 11,648/13,468 in round two; no publication or additional GPU task.

## Reset-followup path audit (still no resource mapping)

Inspected reset callers after establishing actual PE exception-directory function bounds: call 0x18055382f belongs 0x180553780..0x180553847, 0x18059da7f belongs 0x18059d9e0..0x18059de75, 0x180557598 belongs 0x1805574f0..0x1805575ee, and 0x18054aaaf belongs 0x18054a900..0x18054aadc. Important correction: interpreting the whole .pdata raw section as RUNTIME_FUNCTION records produced impossible boundaries; discarded and re-read the PE exception data directory (RVA0x2581a80, size1383432), which is an offset within the section. Unaligned disassembly preceding function starts is not evidence.

The 0x180553780 function returns immediately after resetting object+0x1a28; 0x1805574f0 initializes vtables, resets object+0x1d0 and sibling objects, but does not populate real root-key fields afterwards. The stack descriptor path has runtime object selection and explicit flag writes after reset, but no demonstrated resource-to-key mapping. Stop assuming that a reset caller's following adjacent helper must be the root-key setter; these constructor/reset-only paths cannot supply actual shader bindings. Evidence root-reset-runtime-function-bounds.json, root-reset-descriptor-loader-aligned.asm, root-reset-program-state-owner.asm, root-reset-post-setters.asm. No runtime PSO or roots generated, no game/Wine/GPU started.

## Program consumer selects a device-specific instance first

0x180585e50 accesses program references at descriptor+0xe0 (and +0x120 for another path). Its 0x1805813c0 helper first obtains a device/backend key through virtual slot+0xe28 and looks up a per-program instance list. Only later does the consumer read returned instance metadata via virtual slot+0x50 (e.g. +0x24). Thus resource binding lists are not yet demonstrated to be the serialized root-key input; device-specific program-instance construction remains the missing bridge. No field semantics invented.

Added pe_function_bounds.py: reads the exception data directory rather than the whole named section, verifies table shape/backed span/executable function ranges/sorting, outputs exclusive function boundaries. Three synthetic test groups validate directory offset within section, malformed spans/noncode and missing directory. 44 stage Python tests pass. Actual program-consumer boundaries saved root-program-consumer-function-bounds.json. Static only, game DLL unchanged.

## Device selector implementation and PSO error-path alternative

Confirmed constructor stores vtable base0x181c3f088; its slot+0xe28 resolves0x1805a59e0, which only returns qword device+0x5180. It is a selector getter, not a binding/key generator. Do not keep treating this lookup helper as the missing producer. Searching native-source diagnostics found only root-signature filenames, not a program-source filename. Alternative PSO-specific diagnostic xrefs found0x1805971dd (async CreateGraphicsPipelineState error) and0x18059934d (sync error). Saved source strings and byte-pattern xrefs in root-pso-create-strings.json/root-pso-create-error-refs.json; candidates require aligned disassembly before drawing any PSO layout inference. No game/DLL execution, no guessed state, D3D12 remains incomplete.

## Native graphics descriptor builder established, not a replayable PSO

Aligned synchronous creation function0x180599200..0x1805993f8 calls0x18057c1c0 to build the descriptor passed to device vtable+0x50. An alternate branch uses0x18057c400 and a pipeline stream. The descriptor builder0x18057c1c0..0x18057c3fc clears0x290 bytes and populates the native structure from an engine record; compile-only x64 MinGW header probe pso-layout-offsets.c confirms sizeof=656=0x290 and field offsets. No generated binary executed.

Field source map saved tools/shader-probe/stages/nap-pso-field-sources.json. Notable mapping: root pointer record+0, VS/PS/GS/HS/DS bytecode-pair pointers at+0x10/+0x18/+0x20/+0x28/+0x30 respectively. Eight RTV formats from+0x40..+0x5c, DSV from+0x60, input layout pair from pointed object+0x68 at+0x30, sample count from+0x90. Rasterizer helper adds dynamic depth/slope bias overrides+0x98/+0x9c and cull override+0xa0, plus flags+0xa4. Therefore static Pass state alone does not fully determine actual PSO. Still missing true root serialization, real per-vertex layout, actual attachment/sample values and runtime state overrides; none invented. Static only, no cache publication.

## Chained unwind parent prevents false mid-function entry

Second native descriptor consumer call0x1805a3725 lies in fragment0x1805a32bc..0x1805a3c6a, but UNWIND_INFO has CHAININFO linking parent0x1805a3120..0x1805a32bc. Thus a PE runtime-function range is not necessarily a complete callable entry. Added bounded chain traversal to pe_function_bounds.py, retaining separate fragments (not merging gaps), checking backed span/format/flag conflict/cycles/depth and executable parent bounds. 46 Python regressions pass, including odd unwind-code alignment and cycle rejection. Actual parent bounds saved pso-record-consumer-chained-bounds.json, aligned parent disassembly pso-record-consumer-entry.asm.

The parent loads RSI from second argument (record used at descriptor call), R8 from a separate key/input; an earlier helper0x18058eab0 consumes record+key into a stack object when optional prior state is absent. No demonstrated resource-to-record population yet. This is a real upstream call boundary, not a recovered actual PSO. Do not substitute live pointer fields or initialize unknown values to claim coverage. No Wine/GPU execution or user-cache changes.

## Three parent callers do not populate missing PSO fields

All three relative callers of0x1805a3120 have now been disassembled with chained parent entries:0x1805a5ae0 (call0x1805a5c78),0x1805aa1f0 (call0x1805aa2d6),0x1805aa3a0 (call0x1805aa557). They provide synchronization/dispatch around a pre-existing record rather than constructing its shader/layout/attachment fields. In0x1805aa1f0 RDX is saved to RBP and forwarded unchanged as RDX at call; analogous argument forwarding applies to the other paths. Therefore stop the hypothesis that the immediate three PSO dispatch wrappers will directly expose a resource-to-record setter. Missing values remain missing.

Key helper0x18058eab0 also does NOT construct root bindings: it clears0xd8 bytes, copies stage references, attachments, state pointers and overrides from the already-populated record, masks record+0xa4 with0x1f, adds a separate key and hashes the resulting0xd0-byte payload via0x1806f1f70. This is a key/canonicalization consumer, not a shader/root generator. Evidence pso-caller-a/b/c.asm,pso-key-build.asm,pso-parent-and-key-refs.json. No game or Wine launched; no runtime PSO obtained.

## Actual device call site narrows state provenance (not yet offline reconstruction)

Vtable+0xe58 resolves small device wrapper0x1805aa650; executable byte candidate0x18059b065 verified by aligned full function0x18059ad40..0x18059c12c. It passes RBP+0xf0 as the native-engine PSO record and RBP+0x1a0 as a separate larger descriptor, via actual device R14. Earlier0x18059ae3f copies device RDI+0x4610 into RBP+0x1a0, invokes0x180585e50 on that copy, then copies its+0x38..+0xdf region (0xa8 bytes) to RBP+0xf0. This explicitly relates the larger device descriptor to the PSO record: the native PSO record starts at larger descriptor+0x38, not offset0. The first52 bytes remain a separate root-key area, previously studied; do NOT conflate their layout with PSO record offsets.

Loop mutates actual PSO record flags at+0xa4, topology at+0x94 (from a list entry), and optionally input-layout pointer at+0x68 (from another runtime list), before dispatch. Thus attachment/state defaults copied from the device are not demonstrably the full list of runtime combinations. These instructions narrow real provenance but still do not connect Shader resources to all required root/record values. Evidence pso-actual-device-caller.asm, pso-slot-e58-candidates.json, pso-device-small-dispatch.asm. Device wrapper+0xe48 includes a separate local descriptor preparation and must not be mistaken for a plain forwarding path. No live capture, DLL execution or generated PSO performed.

## Stage preparation is not root-key generation; leaf setters lack pdata

Completed the tail of0x180585e50 through0x18058606e: only stage mask metadata at larger descriptor+0x78..+0x98 and sample-count-related+0xc8 are written. First52 bytes are not populated here. This agrees with the earlier exclusion, so stop treating stage preparation as a root generator.

Capstone scan of executable0x180580000..0x1805b0000 found only six direct write candidates into device+0x4648..+0x46ef, including known topology/input-layout mutations and a leaf setter0x1805acb30..0x1805acb44. Aligned leaf body copies EDX to device+0x1fa0, marks device+0x1fcc dirty, then copies EDX to device+0x46e8 (PSO record+0xa0, rasterizer cull override). This is a runtime setter, not static shader metadata. No exception-directory match for this leaf: missing pdata coverage is NOT evidence of missing function/code. Existing boundary helper intentionally returns no match, rather than inventing a boundary. Saved pso-record-direct-writes.json as candidates only. Initial scan stopped on undecodable padding and was discarded; corrected scan enabled skipdata and counted50406 instructions, but byte-linear scan still requires aligned confirmation for each use. Root pointer/attachments missing; no emitted PSO, no runtime execution.

## State-apply path connects exact root-key copy to the request

Followed actual caller0x18059ceb0..0x18059d61f into0x18055ce20 (including chained tails0x18055cfba..0x18055d0bd),0x180559d60 and0x1805853e0. The first function compares already prepared descriptor fields and calls device+0xe40/+0xe48 for prior/native PSO preparation; it is not the missing binding producer.0x180559d60 forwards descriptor to state apply0x1805853e0. At0x18058575a..0x180585773, the latter copies input descriptor bytes0..51 into cached descriptor, then absent supplied handle requests native root object via device slot+0xde8 at0x180585798, stores object at cached descriptor+0x208 and passes root-object+0x38 to a separate binding callback. Exact request provenance now confirmed, but the input key remains pre-existing; not recovered from resources.

Program-selection helper0x1805799e0 consumes actual per-device Shader instances (0x1805813c0 and device slot+0xe28) and builds/chooses stage data; analyze separately rather than claiming resource slots equal root-key fields. Saved pso-descriptor-mutator.asm,pso-descriptor-prepare-tail.asm,pso-descriptor-state-apply.asm,pso-apply-prepared-state.asm,pso-program-state-select.asm. No runtime root serialized, actual PSO generation still blocked by missing real key/vertex/attachments. Static only.

## Program-selection branch did not establish root-key mutation

0x1805799e0..0x18057a02b direct writes to the input descriptor (R14) target+0x220,+0x228 for stage allocation/selection handles; per-device indirect creation is called for program instances. These accesses do not establish that it generates descriptor bytes0..51. Suspend this branch rather than claim root-key reconstruction based on program-instance selection. No game, Wine or new GPU task launched.

## Compute PSO creation path located independently

Raw string at file0x1c3f4c8 includes a trailing newline before NUL; previous exact-NUL queries without newline could not find it (not absence of compute creation). Explicit PE-mapped target0x181c40cc8 yields RIP reference0x180598f50. PE exception entry confirms whole function0x180598f20..0x180598f6f (no chained parents). Disassembly forwards incoming descriptor RCX via RBX to native device slot+0x58, with IID at0x181c3df70 and output handle, checks HRESULT and logs compute PSO failure. This locates a native compute-creation wrapper but does not reconstruct its incoming descriptor/root signature. Saved nap-compute-pso-references.json and nap-compute-pso-create.asm. Static only; no root/PSO fabricated or executed. Next inspect actual callers for descriptor fill, separately from graphics attachments.

## Compute creator is passed as cache callback, not directly called

References to0x180598f20 occur at0x1805a4f37 and0x1805a4f7a. Exception table has no entries for these small thunk regions; explicit surrounding disassembly shows aligned leaf thunks at0x1805a4f30 and0x1805a4f50 with trailing INT3, not fabricated full exception-bound functions. They load device+0x5540, pass creator in R8, tail-jump0x18058c8d0 (second has optional alternate device+0x5548 branch). PE-bounded0x18058c8d0..0x18058cc1c preserves incoming descriptor RDX as RSI and creator as R15, does cache lookup0x18058d840, then on miss at0x18058caf6 passes same descriptor RSI in RCX to callback. It copies descriptor bytes0..0x37 plus resulting handle into64-byte cache records. This is lookup/creation of an existing descriptor, not generation of root signature. Actual caller-to-native compute route connected; root/CS descriptor preparation remains upstream. Saved nap-compute-pso-callers.json,nap-compute-callback-region.asm,nap-compute-cache-create.asm. No runtime or new GPU operations.

## Compute request dispatch confirmed against installed table

Use previously constructor-confirmed device dispatch table0x181c3f088, not a new guessed table boundary. Native compute request pointers at0x181c3fe68->0x1805a4f30 and0x181c3fed8->0x1805a4f50 therefore occupy+0xde0/+0xe50. Wrapper0x1805a4f90 loads global device and jumps through+0xde0. References to wrapper yield only absolute pointer0x181c3f030 (not a direct call). Executable-section FF /2,/4 disp32+0xde0 candidate scan finds only that wrapper instruction0x1805a4f9b. These are negative limited searches, not proof of no callers and not descriptor-generation evidence. Do not assign the neighboring pointer region a class/vtable base without independent constructor evidence. Saved nap-compute-request-callers.json and nap-compute-slot-candidates.json; upstream description still missing, no PSO built.

## Actual compute PSO descriptor assembly found (not just cache forwarding)

Operand-aware disassembly candidate pass over renderer region found indirect slot load+0xe50 at0x18058529d, missed by direct FF slot-call search because target is first loaded into R9 then called. PE confirms enclosing0x180585190..0x1805853df. At0x180585234..249 it requests root via device+0xde8 using input RBX; at0x180585272..279 it copies16 bytes input+0x38 into stack native descriptor+8, then stores returned root-object+0x38 as native descriptor.pRootSignature. Other descriptor fields are explicitly zero-initialized by game code (not our guessed defaults), and device+0xe50 invoked at0x1805852a7 with stack descriptor RDX and original input R8. Native compute descriptor assembly is now mapped; actual input key bytes0..51 and program payload provenance remain upstream. Root key copied into cached state later0x1805852bb..2d7, not generated here. Saved nap-compute-slot-load-candidates.json and nap-compute-descriptor-prepare.asm. No roots/PSOs emitted or executed.

Concurrent task capacity snapshot: completed9824/13468, remaining3644; main snapshots1612619 bytes vs64MiB merge cap. All evidence/logs12398866 bytes vs512MiB retention cap. Latest existing task monitor reports available22280404KiB, GPUActive376096KiB. Capacity/monitor snapshot only, not hit acceptance.

## Two compute-state wrappers do not produce incoming key

PE-bounded callers0x180559c10..0x180559cf9 and0x180559d00..0x180559d53 call compute prepare at0x180559c3b/0x180559d28. Each shifts original RDX descriptor into R8 and R8 into R9, passes original object as RDX and state cache object+0x408 or+0x1d0 as RCX. The first resets other state after root change; second only marks dirty flag. Neither generates incoming root bytes. Their own reference scan yields absolute pointers0x181c36f70/0x181c36fa0, no direct call candidates. These pointer identities alone are not independent proof of vtable boundaries/classes. Saved nap-compute-prepare-callers.json,nap-compute-state-callers.asm,nap-compute-state-consumers.json. Do not treat state cache offsets as source resource layout. No roots synthesized or runtime started.

## Compute-state dispatch table has constructor proof

Candidate table start0x181c36f00 was first selected only as a pointer-region hypothesis, then independently confirmed: PE-bounded constructor0x1805572b0..0x1805574e8 loads0x181c36f00 at0x1805572dd and stores it to object offset0 at0x1805572e4. Thus wrapper pointers0x181c36f70/0x181c36fa0 are slots+0x70/+0xa0 on this installed table. Other references at0x1805583da/0x18055847a remain to inspect, not assumed constructors. Slot-call candidate scan finds33 renderer-region uses across different objects/interfaces; equal slot offset alone is not a resolved edge. Need receiver provenance before attributing any to compute state. Saved nap-compute-state-table-base.json,nap-compute-state-table-install.asm,nap-compute-state-slot-call-candidates.json. No actual key/layout recovered or PSO emitted.

## Reject slot-number-only attribution after three mismatched candidates

PE/chained-unwind bounded checks of candidates0x18059d703,0x18059dad9,0x1805828a2 reject them as compute-state wrapper edges: first passes computed primitive integer in EDX from command-list-like object returned0x18055c440; second passes EDX=4; third passes EDX=0,R8D=1 plus query output buffer. None supplies the descriptor pointer expected by0x180559c10/0x180559d00. Stop the hypothesis that matching+0x70/+0xa0 alone selects the compute interface. These checks are not resource-key reconstruction. Need independently proven receiver construction/provenance; don't keep substituting more offset matches as progress. Saved nap-compute-dispatch-candidate.asm,candidate2.asm,candidate3.asm. No runtime operations.

## Installed compute-state object is pool-managed, not a Shader resource

Constructor callers resolved via PE:0x180574640..0x1805749c6 (call0x18057493e) and0x18057fd80..0x18057fe15 (tail0x18057fe05). Both first retrieve existing objects from pool-like owner fields; absent one, allocate0xa0 bytes and call installed-table constructor0x1805572b0 with mode2 or0. First registers returned object in owner collection and passes a separate pointer to nested command object (via0x18055c440) callback+0xd0. These paths establish state-object lifecycle but show no Shader binding/root-key generation. Don't mistake owner pool offsets+0x70/+0x30 for Shader resource structures. Saved nap-compute-state-constructor-callers.json,nap-compute-state-owner-constructor.asm,nap-compute-state-derived-constructor.asm. Continue only along data-bearing descriptor provenance, not more pool management.

## Remaining installed-table references are teardown, not descriptor sources

PE-bounded0x1805583d0..0x18055843a and0x180558440..0x1805584db both restore installed table0x181c36f00 then release object+8/+0x10 via slot+0x10 and tail-call cleanup0x180558120; second additionally tears down four members at+0xa8 with stride0x48. These are teardown-like lifecycle paths, not incoming compute descriptor/root-key producers. Saved nap-compute-state-table-other-refs.asm. This closes the two outstanding table references from constructor-proof section, not Shader→root-key mapping. Avoid returning to state-table references as a purported resource-binding source. Static only, no game/Wine/driver execution.

## Compute resource-to-program data edge, independently located

Resource binding-limit error text at raw0x1c901d0 maps toVA0x181c919d0; explicit mapped-address query finds0x180ad551b in PE-bounded0x180ad5280..0x180ad5f64. Text query without trailing nonprintable bytes had no target; used raw mapped address instead of assuming absence. This resource-building function loads code pointer/length from input+0xa8/+0xb8 at0x180ad540a..12 and calls current device slot+0xa98 at0x180ad541a, then stores returned handle in per-kernel structure. On constructor-proven D3D12 device table0x181c3f088, slot+0xa98 maps to PE-bounded0x180598f70..0x180598fd4: allocate R9 bytes, copy from R8, allocate16-byte wrapper and store copied pointer+length. No root-key production in this bytecode-copy path. Thus a data-bearing resource→device-program edge is confirmed, but actual root-key bytes still unknown; must follow wrapper consumers, not infer a binding layout from this handle. Same resource function uses slot+0xab0 (D3D12 handler0x180598e40) to allocate count-sized objects, not to create a root signature. Slot+0xaa8 resolves to stub0x1800c0480 on this table. Saved nap-compute-resource-binding-refs.json,nap-compute-resource-binding-build.asm,nap-compute-bytecode-consumer.asm,nap-compute-resource-device-handler.asm. No DLL execution, game launch or GPU task. Raw bytes copied by a handler are not driver precompilation evidence.

## Do not misclassify nested metadata destruction as backend preprocessing

Resource builder's call0x180ae1e10 is cleanup of an owned array: test ownership bit at+0x18, destroy members at stride0x28 via0x1800f9d80, free backing memory and zero pointer/count/flags. Although located next to backend branching in caller, it is not Shader→root-key translation. Entry fragment ends0x180ae1e2b; disassembly preserved through explicit return0x180ae1e88, with later adjacent functions excluded from this interpretation. Saved nap-compute-backend-preprocess.asm (historical filename, not proven semantics). Device-table neighbor+0xa90 is leaf thunk0x1805a6da0 (adjust device+0x2be8 and jump0x1805516f0), but adjacency alone does not connect it to this resource builder; no caller attribution or root-key claim made. Root-key producer still unresolved. No driver/game operations.

## Compute state reset and flag getter resolved (not a descriptor producer)

Installed device table+0xa88 points to leaf0x180596a60 (adjust RCX+0x2be8, tail0x18054eca0); PE-bounded target0x18054eca0..0x18054ecd7 zeros96 bytes at subobject+0x19c0, resets flag+0x1a20, calls0x1805ab740 with subobject+0x1c60, marks subobject dirty. Neighbor+0xa90 leaf0x1805a6da0 adjusts same subobject and tails0x1805516f0, an8-byte leaf getter returning flag+0x1a20 (endsRET, INT3 padding, no pdata). Thus these two installed slots are reset/getter state operations, not submission/translation; do not call them compute creation merely due table adjacency. Candidate compute state storage is device+0x45a8 (0x2be8+0x19c0), distinct from graphics descriptor+0x4610; reset zeros are not live root-key values. Need actual writes and consumer link before treating it as root-key structure. Saved nap-compute-device-a88.asm,nap-compute-device-a88-target.asm,nap-compute-device-a90-target.asm. No execution or inferred PSO values.

## Candidate state block is indexed binding state, not established compute key

Operand-aware scan(renderer0x180540000..0x1805c0000) found subobject+0x19c0 writes; confirmed PE entry0x18054d2b0..0x18054d3bd uses EDX as index, writes inputR8 to+0x19e0[index*8], zeroes+0x19c0[index*4], sets+0x1a20 flag, and performs resource-map lookup. This is indexed resource state, not a contiguous52-byte key fill. Constructor-like0x180553780..0x180553847 separately zeros96 bytes+0x19c0 and then initializes distinct+0x1a28 via0x180582e70. +0x2be8+0x1a28 equals known graphics descriptor+0x4610. Therefore suspend attribution of +0x45a8/+0x19c0 as a compute root-key structure; preceding section intentionally called it only a candidate, now writes contradict that hypothesis. Offset matches do not prove interface/compute ownership. Saved nap-compute-state-displacement-candidates.json,nap-compute-state-writer1.asm,nap-compute-state-block-write.asm. Capstone access metadata reported a movups store as non-write in another candidate, so manual opcode/operand verification remains required, not relying on access flags alone. No real PSO generated or runtime started.

## Do not name slot+0xab8 compute dispatch: it releases allocated resources

Installed handler0x180599e50 checks each object against device+0x4860 slot array+0x1f80..+0x1ff8, clears matching references, frees object+8 allocation, then frees64-byte object. Entry fragment0x180599e50..0x180599e62 branches toRET0x18059a050; preserved whole disassembly through that return. Thus slot+0xab8 pairs with allocation-like+0xab0, not a compute dispatch/descriptor producer. Historical nap-compute-dispatch-device-entry.asm name is candidate-only, now disproved. Resource builder0x180ad5280 has tail caller PE-bounded0x180ad39f0..0x180ad3a13 that calls0x180ad6aa0 and0x180ad6bc0 on the same object before build; these are actual upstream edges, not table-adjacency inference, but their semantics remain unverified. Saved nap-compute-resource-build-callers.json,nap-compute-resource-build-thunk.asm. No runtime/GPU work and no root-key recovery claim.

## Rebuild thunk first releases old device programs and host arrays

Followed chained PE fragments to actual ends:0x180ad6aa0 has entry fragment..6ae4, body..6b83 and epilogue..6bb7; loops kernel stride0x9c8, calls device+0xaa0 for each old program, frees/zeros owned kernel+0x928 data, then tails device+0xab8 on resource+0x108 allocation array (same release handler independently established above).0x180ad6bc0 chained body..6cbe destroys old resource+0x60 kernel array and frees backing memory, zeroes+0x60/+0x68/+0x70/+0x78 and clears containers. Thus the two real predecessor calls are teardown of previous instances, not resource binding→root-key conversion; actual build follows only afterwards. Don't follow these cleanup helpers as root-generation candidates. Saved full nap-compute-resource-upstream1.asm,nap-compute-resource-upstream2.asm; no root key or PSO built. Static only.

### 计算绑定前的计数重置（全量队列完成后）
- 核实同一设备对象的真实顺序：`0x180ad439e` 调用设备表 `+0xaf8`，随后 `0x180ad4403` 调用 `+0xac8` 提交 CB 绑定。两份已定位的设备表中，这两个槽分别指向 `0x1805aca80` 与 `0x1805adeb0`。
- `0x1805aca80` 是无异常目录记录的叶函数：清零 device+0x4870 的两个字节（SRV／CBV）以及 device+0x4872（采样器）。因此本调用分支的 CBV 高水位不是继承上一份程序的计数；此前对局部 setter 的疑点在此分支解除，不推广到所有调用方。
- 证据 `nap-compute-reset-before-bind.json` 保存 DLL SHA-256、两个表和调用地址。`nap-compute-root-sources.json` 已按该事实修订。716 条计算入口的绑定字段另存 `nap-compute-binding-encoding-inventory.json`，尚未还原运行时资源句柄编码，不能据此直接生成实际 PSO。
- 另核对设备表 +0xaa8 为直接返回的空实现，不能把相邻的“后端预处理”调用当成绑定编码生成器。未新增测试、未启动游戏或 GPU 任务。
