/* Compile only: x86_64-w64-mingw32-gcc -S -o offsets.s this-file.c
 * No Windows execution or graphics API calls. Values come from installed headers.
 */
#include <stddef.h>
#include <d3d12.h>
#define OFFSET(member) const unsigned long pso_offset_##member = offsetof(D3D12_GRAPHICS_PIPELINE_STATE_DESC, member)
const unsigned long pso_descriptor_size = sizeof(D3D12_GRAPHICS_PIPELINE_STATE_DESC);
OFFSET(pRootSignature);
OFFSET(VS); OFFSET(PS); OFFSET(DS); OFFSET(HS); OFFSET(GS);
OFFSET(StreamOutput); OFFSET(BlendState); OFFSET(SampleMask);
OFFSET(RasterizerState); OFFSET(DepthStencilState); OFFSET(InputLayout);
OFFSET(IBStripCutValue); OFFSET(PrimitiveTopologyType); OFFSET(NumRenderTargets);
OFFSET(RTVFormats); OFFSET(DSVFormat); OFFSET(SampleDesc); OFFSET(NodeMask);
OFFSET(CachedPSO); OFFSET(Flags);
