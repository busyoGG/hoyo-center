/* Offline root-signature dump: deserialize a captured D3D12 root signature blob
   with the stock vkd3d-proton deserializer and print its description.
   Build: x86_64-w64-mingw32-gcc -O2 rsdump.c -o rsdump.exe */
#define COBJMACROS
#include <windows.h>
#include <d3d12.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <initguid.h>

typedef HRESULT (WINAPI *deser_fn)(const void*, SIZE_T, REFIID, void**);

static const GUID k_iid_deser = {0x34ab647b,0x3cc8,0x46ac,{0x84,0x1b,0xc0,0x96,0x56,0x45,0xc0,0x46}};

static const char *type_name(int t) {
    switch (t) {
    case D3D12_DESCRIPTOR_RANGE_TYPE_SRV: return "srv";
    case D3D12_DESCRIPTOR_RANGE_TYPE_UAV: return "uav";
    case D3D12_DESCRIPTOR_RANGE_TYPE_CBV: return "cbv";
    case D3D12_DESCRIPTOR_RANGE_TYPE_SAMPLER: return "sampler";
    }
    return "?";
}

static void print_desc(const D3D12_ROOT_SIGNATURE_DESC *d) {
    printf("flags=0x%x params=%u samplers=%u\n", d->Flags, d->NumParameters, d->NumStaticSamplers);
    for (UINT i = 0; i < d->NumParameters; i++) {
        const D3D12_ROOT_PARAMETER *p = &d->pParameters[i];
        if (p->ParameterType == D3D12_ROOT_PARAMETER_TYPE_DESCRIPTOR_TABLE) {
            printf("param %u table ranges=%u vis=%d", i, p->DescriptorTable.NumDescriptorRanges, (int)p->ShaderVisibility);
            for (UINT r = 0; r < p->DescriptorTable.NumDescriptorRanges; r++) {
                const D3D12_DESCRIPTOR_RANGE *rg = &p->DescriptorTable.pDescriptorRanges[r];
                printf(" [%s n=%u reg=%u space=%u]", type_name(rg->RangeType), rg->NumDescriptors,
                       rg->BaseShaderRegister, rg->RegisterSpace);
            }
            printf("\n");
        } else if (p->ParameterType == D3D12_ROOT_PARAMETER_TYPE_32BIT_CONSTANTS) {
            printf("param %u constants=%u reg=%u space=%u vis=%d\n", i, p->Constants.Num32BitValues,
                   p->Constants.ShaderRegister, p->Constants.RegisterSpace, (int)p->ShaderVisibility);
        } else {
            printf("param %u %s reg=%u space=%u vis=%d\n", i,
                   p->ParameterType == D3D12_ROOT_PARAMETER_TYPE_CBV ? "cbv" :
                   p->ParameterType == D3D12_ROOT_PARAMETER_TYPE_SRV ? "srv" : "uav",
                   p->Descriptor.ShaderRegister, p->Descriptor.RegisterSpace, (int)p->ShaderVisibility);
        }
    }
    for (UINT i = 0; i < d->NumStaticSamplers; i++) {
        const D3D12_STATIC_SAMPLER_DESC *s = &d->pStaticSamplers[i];
        printf("static sampler reg=%u space=%u filter=%d vis=%d\n", s->ShaderRegister, s->RegisterSpace,
               (int)s->Filter, (int)s->ShaderVisibility);
    }
}

int main(int argc, char **argv) {
    if (argc < 2) { fprintf(stderr, "usage: rsdump.exe <blob>\n"); return 2; }
    FILE *f = fopen(argv[1], "rb");
    if (!f) { perror("open"); return 2; }
    fseek(f, 0, SEEK_END); long n = ftell(f); fseek(f, 0, SEEK_SET);
    void *blob = malloc((size_t)n);
    if (fread(blob, 1, (size_t)n, f) != (size_t)n) { fprintf(stderr, "read failed\n"); return 2; }
    fclose(f);

    HMODULE mod = LoadLibraryA("d3d12.dll");
    if (!mod) { fprintf(stderr, "no d3d12.dll\n"); return 2; }
    deser_fn deser = (deser_fn)GetProcAddress(mod, "D3D12CreateRootSignatureDeserializer");
    if (!deser) { fprintf(stderr, "no deserializer\n"); return 2; }
    ID3D12RootSignatureDeserializer *d = NULL;
    HRESULT hr = deser(blob, (SIZE_T)n, &k_iid_deser, (void **)&d);
    if (hr != S_OK) { printf("deserialize hr=0x%lx\n", (unsigned long)hr); return 1; }
    const D3D12_ROOT_SIGNATURE_DESC *desc = NULL;
    desc = ID3D12RootSignatureDeserializer_GetRootSignatureDesc(d);
    if (!desc) { printf("no desc\n"); return 1; }
    print_desc(desc);
    return 0;
}
