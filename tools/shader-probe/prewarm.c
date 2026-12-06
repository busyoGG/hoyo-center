/* Research-only D3D11 shader creation probe. Never executes game DXBC on the GPU. */
#define COBJMACROS
#include <windows.h>
#include <d3d11.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int main(int argc, char **argv) {
    /* --query requires the explicitly patched research DLL. Original DLLs are never guessed by ABI. */
    int query_mode = argc > 1 && !strcmp(argv[1], "--query");
    unsigned drain_ms = argc > 1 && !query_mode ? (unsigned)strtoul(argv[1], NULL, 10) : 3000;
    typedef HRESULT (WINAPI *QueryTasks)(ID3D11Device *, UINT64 *, UINT64 *);
    QueryTasks query = NULL;
    ID3D11Device *device = NULL;
    ID3D11DeviceContext *context = NULL;
    D3D_FEATURE_LEVEL level;
    HRESULT hr = D3D11CreateDevice(NULL, D3D_DRIVER_TYPE_HARDWARE, NULL, 0, NULL, 0,
        D3D11_SDK_VERSION, &device, &level, &context);
    if (FAILED(hr)) { fprintf(stderr, "DEVICE_FAIL %08lx\n", hr); return 1; }
    fprintf(stderr, "FEATURE_LEVEL %04x\n", level);
    if (query_mode) {
        query = (QueryTasks)(void *)GetProcAddress(GetModuleHandleA("d3d11.dll"), "HoyoQueryCompilerTasks");
        if (!query) {
            fprintf(stderr, "COMPILER_QUERY_UNAVAILABLE\n");
            ID3D11DeviceContext_Release(context);
            ID3D11Device_Release(device);
            return 4;
        }
    }
    WIN32_FIND_DATAA entry;
    HANDLE find = FindFirstFileA("dxbc\\*.dxbc", &entry);
    if (find == INVALID_HANDLE_VALUE) {
        ID3D11DeviceContext_Release(context);
        ID3D11Device_Release(device);
        return 2;
    }
    unsigned created = 0, failed = 0;
    LARGE_INTEGER start, end, freq;
    QueryPerformanceFrequency(&freq);
    QueryPerformanceCounter(&start);
    do {
        char path[MAX_PATH + 6];
        snprintf(path, sizeof path, "dxbc/%s", entry.cFileName);
        FILE *file = fopen(path, "rb");
        if (!file) { failed++; continue; }
        fseek(file, 0, SEEK_END);
        long file_size = ftell(file);
        rewind(file);
        uint8_t *bytes = file_size >= 32 ? malloc((size_t)file_size) : NULL;
        if (!bytes) { fclose(file); failed++; continue; }
        size_t size = (size_t)file_size;
        if (fread(bytes, 1, size, file) != size) {
            fclose(file); free(bytes); failed++; continue;
        }
        fclose(file);
        int stage = -1;
        uint32_t count = *(uint32_t *)(bytes + 28);
        if (!memcmp(bytes, "DXBC", 4) && *(uint32_t *)(bytes + 24) == size && count <= (size - 32) / 4) {
            for (uint32_t k = 0; k < count; k++) {
                uint32_t offset = *(uint32_t *)(bytes + 32 + 4 * k);
                if (offset < 32 + 4 * count || offset > size - 16) break;
                uint32_t length = *(uint32_t *)(bytes + offset + 4);
                if (length < 8 || length > size - offset - 8) break;
                if (!memcmp(bytes + offset, "SHDR", 4) || !memcmp(bytes + offset, "SHEX", 4)) {
                    stage = *(uint32_t *)(bytes + offset + 8) >> 16;
                    break;
                }
            }
        }
        IUnknown *shader = NULL;
        switch (stage) {
        case 0: hr = ID3D11Device_CreatePixelShader(device, bytes, size, NULL, (ID3D11PixelShader **)&shader); break;
        case 1: hr = ID3D11Device_CreateVertexShader(device, bytes, size, NULL, (ID3D11VertexShader **)&shader); break;
        case 2: hr = ID3D11Device_CreateGeometryShader(device, bytes, size, NULL, (ID3D11GeometryShader **)&shader); break;
        case 3: hr = ID3D11Device_CreateHullShader(device, bytes, size, NULL, (ID3D11HullShader **)&shader); break;
        case 4: hr = ID3D11Device_CreateDomainShader(device, bytes, size, NULL, (ID3D11DomainShader **)&shader); break;
        case 5: hr = ID3D11Device_CreateComputeShader(device, bytes, size, NULL, (ID3D11ComputeShader **)&shader); break;
        default: hr = E_INVALIDARG;
        }
        if (FAILED(hr)) {
            failed++;
            fprintf(stderr, "SHADER_FAIL %d %08lx %s\n", stage, hr, entry.cFileName);
        } else {
            created++;
            IUnknown_Release(shader);
        }
        free(bytes);
    } while (FindNextFileA(find, &entry));
    FindClose(find);
    ID3D11DeviceContext_Flush(context);
    int drained = 0;
    if (query_mode) {
        UINT64 completed = 0, total = 0;
        hr = query(device, &completed, &total);
        if (SUCCEEDED(hr) && total) {
            UINT64 target = total;
            ULONGLONG deadline = GetTickCount64() + 120000;
            fprintf(stderr, "COMPILER_BEGIN completed=%llu total=%llu\n", completed, total);
            for (;;) {
                if (FAILED(hr) || total != target) break;
                if (completed == target) { drained = 1; break; }
                if (GetTickCount64() >= deadline) break;
                Sleep(10);
                hr = query(device, &completed, &total);
            }
            fprintf(stderr, "COMPILER_END completed=%llu total=%llu drained=%d\n", completed, total, drained);
        }
        if (!drained) fprintf(stderr, "COMPILER_DRAIN_FAILED\n");
    } else {
        Sleep(drain_ms);
    }
    ID3D11DeviceContext_Release(context);
    ID3D11Device_Release(device);
    QueryPerformanceCounter(&end);
    printf("created=%u failed=%u drained=%d drain_ms=%u wall_seconds=%.6f\n", created, failed, drained, query_mode ? 0 : drain_ms,
        (double)(end.QuadPart - start.QuadPart) / freq.QuadPart);
    return query_mode && !drained ? 4 : failed || !created ? 3 : 0;
}
