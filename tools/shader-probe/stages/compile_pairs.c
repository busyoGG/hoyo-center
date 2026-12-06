/* Research GPL path: patched DLL, no draws. Stock path: zero-vertex indirect draw only. */
#define COBJMACROS
#include <windows.h>
#include <d3d11.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef HRESULT (WINAPI *CompilePair)(ID3D11Device*,ID3D11VertexShader*,ID3D11HullShader*,ID3D11DomainShader*,ID3D11GeometryShader*);
static unsigned declaration(const void *bytes,size_t size,unsigned opcode) {
  const unsigned char *b=bytes;
  if(size<32)return 0;
  unsigned count=*(const unsigned*)(b+28);
  for(unsigned i=0;i<count;i++) {
    unsigned o=*(const unsigned*)(b+32+4*i);
    if(o+16>size || (memcmp(b+o,"SHEX",4)&&memcmp(b+o,"SHDR",4)))continue;
    const unsigned *w=(const unsigned*)(b+o+8);unsigned n=*(const unsigned*)(b+o+4)/4;
    for(unsigned j=2;j<n;) {
      unsigned token=w[j],length=(token>>24)&127;
      if((token&2047)==opcode)return (token>>11)&63;
      if(!length)break;
      j+=length;
    }
  }
  return 0;
}
static D3D11_PRIMITIVE_TOPOLOGY geometry_topology(unsigned primitive) {
  switch(primitive) {
    case 1:return D3D11_PRIMITIVE_TOPOLOGY_POINTLIST;
    case 2:return D3D11_PRIMITIVE_TOPOLOGY_LINELIST;
    case 3:return D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST;
    case 6:return D3D11_PRIMITIVE_TOPOLOGY_LINELIST_ADJ;
    case 7:return D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST_ADJ;
    default:return D3D11_PRIMITIVE_TOPOLOGY_UNDEFINED;
  }
}
int main(int argc,char **argv) {
  int stock=argc==3 && !strcmp(argv[2],"--stock-zero");
  if(argc!=2 && !stock) return 2;
  FILE *list=fopen(argv[1],"r"); if(!list)return 2;
  ID3D11Device *d=NULL; ID3D11DeviceContext *ctx=NULL;
  HRESULT hr=D3D11CreateDevice(NULL,D3D_DRIVER_TYPE_HARDWARE,NULL,0,NULL,0,D3D11_SDK_VERSION,&d,NULL,&ctx);
  if(FAILED(hr)){fprintf(stderr,"DEVICE_FAIL %08lx\n",hr);return 1;}
  CompilePair compile=(CompilePair)(void*)GetProcAddress(GetModuleHandleA("d3d11.dll"),"HoyoCompilePreRaster");
  if(!stock && !compile){fprintf(stderr,"MISSING_RESEARCH_EXPORT\n");return 4;}
  ID3D11Buffer *args=NULL;ID3D11Texture2D *target=NULL;ID3D11RenderTargetView *rtv=NULL;
  ID3D11Query *event=NULL;
  if(stock) {
    const unsigned zero[4]={0,0,0,0};
    D3D11_BUFFER_DESC bd={0};bd.ByteWidth=sizeof zero;bd.Usage=D3D11_USAGE_DEFAULT;bd.MiscFlags=D3D11_RESOURCE_MISC_DRAWINDIRECT_ARGS;
    D3D11_SUBRESOURCE_DATA data={zero,0,0};hr=ID3D11Device_CreateBuffer(d,&bd,&data,&args);if(FAILED(hr))return 1;
    D3D11_TEXTURE2D_DESC td={0};td.Width=td.Height=td.MipLevels=td.ArraySize=1;td.Format=DXGI_FORMAT_R8G8B8A8_UNORM;td.SampleDesc.Count=1;td.BindFlags=D3D11_BIND_RENDER_TARGET;
    hr=ID3D11Device_CreateTexture2D(d,&td,NULL,&target);if(FAILED(hr))return 1;
    hr=ID3D11Device_CreateRenderTargetView(d,(ID3D11Resource*)target,NULL,&rtv);if(FAILED(hr))return 1;
    D3D11_QUERY_DESC q={D3D11_QUERY_EVENT,0};hr=ID3D11Device_CreateQuery(d,&q,&event);if(FAILED(hr))return 1;
    ID3D11DeviceContext_OMSetRenderTargets(ctx,1,&rtv,NULL);
    D3D11_VIEWPORT vp={0,0,1,1,0,1};ID3D11DeviceContext_RSSetViewports(ctx,1,&vp);
  }
  char line[1024]; unsigned total=0,failed=0;
  while(fgets(line,sizeof line,list)) {
    ID3D11VertexShader *vs=NULL;ID3D11HullShader *hs=NULL;ID3D11DomainShader *ds=NULL;ID3D11GeometryShader *gs=NULL;ID3D11PixelShader *ps=NULL;ID3D11ComputeShader *cs=NULL;
    int bad=0;unsigned patch=0,primitive=0;
    for(char *token=strtok(line," \r\n");token;token=strtok(NULL," \r\n")) {
      char path[160];char *eq=strchr(token,'=');if(!eq){bad=1;break;}*eq++=0;
      snprintf(path,sizeof path,"dxbc/%s.dxbc",eq);FILE *f=fopen(path,"rb");if(!f){bad=1;break;}
      fseek(f,0,SEEK_END);long n=ftell(f);rewind(f);void *b=n>0?malloc(n):NULL;
      if(!b || fread(b,1,n,f)!=(size_t)n){fclose(f);free(b);bad=1;break;}fclose(f);
      if(!strcmp(token,"vs"))hr=ID3D11Device_CreateVertexShader(d,b,n,NULL,&vs);
      else if(!strcmp(token,"hs"))hr=ID3D11Device_CreateHullShader(d,b,n,NULL,&hs);
      else if(!strcmp(token,"ds"))hr=ID3D11Device_CreateDomainShader(d,b,n,NULL,&ds);
      else if(!strcmp(token,"gs"))hr=ID3D11Device_CreateGeometryShader(d,b,n,NULL,&gs);
      else if(!strcmp(token,"ps"))hr=ID3D11Device_CreatePixelShader(d,b,n,NULL,&ps);
      else if(!strcmp(token,"cs"))hr=ID3D11Device_CreateComputeShader(d,b,n,NULL,&cs);
      else hr=E_INVALIDARG;
      if(!strcmp(token,"hs"))patch=declaration(b,n,147);
      if(!strcmp(token,"gs"))primitive=declaration(b,n,93);
      free(b);if(FAILED(hr)){bad=1;break;}
    }
    if(!bad && stock) {
      if((hs && (patch<1||patch>32)) || (gs && geometry_topology(primitive)==D3D11_PRIMITIVE_TOPOLOGY_UNDEFINED)) {hr=E_INVALIDARG;bad=1;}
      else {
        ID3D11DeviceContext_VSSetShader(ctx,vs,NULL,0);ID3D11DeviceContext_HSSetShader(ctx,hs,NULL,0);
        ID3D11DeviceContext_DSSetShader(ctx,ds,NULL,0);ID3D11DeviceContext_GSSetShader(ctx,gs,NULL,0);
        ID3D11DeviceContext_PSSetShader(ctx,ps,NULL,0);
        ID3D11DeviceContext_IASetPrimitiveTopology(ctx,hs?(D3D11_PRIMITIVE_TOPOLOGY)(32+patch):(gs?geometry_topology(primitive):D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST));
        if(cs) {ID3D11DeviceContext_CSSetShader(ctx,cs,NULL,0);ID3D11DeviceContext_DispatchIndirect(ctx,args,0);}
        else ID3D11DeviceContext_DrawInstancedIndirect(ctx,args,0);
        ID3D11DeviceContext_End(ctx,(ID3D11Asynchronous*)event);ID3D11DeviceContext_Flush(ctx);
        ULONGLONG deadline=GetTickCount64()+15000;BOOL done=FALSE;
        do {hr=ID3D11DeviceContext_GetData(ctx,(ID3D11Asynchronous*)event,&done,sizeof done,0);if(hr!=S_FALSE)break;Sleep(1);}while(GetTickCount64()<deadline);
        if(hr==S_FALSE || (SUCCEEDED(hr) && !done))hr=E_FAIL;
        if(SUCCEEDED(hr))hr=ID3D11Device_GetDeviceRemovedReason(d);
        bad=FAILED(hr);
      }
    } else if(!bad){hr=compile(d,vs,hs,ds,gs);bad=FAILED(hr);}
    total++;failed+=bad;fprintf(stderr,"PAIR %u %s hr=%08lx\n",total,bad?"FAIL":stock?"ZERO_DRAW_COMPLETE":"HANDLE_OK",hr);fflush(stderr);
    if(vs) ID3D11VertexShader_Release(vs);
    if(hs) ID3D11HullShader_Release(hs);
    if(ds) ID3D11DomainShader_Release(ds);
    if(gs) ID3D11GeometryShader_Release(gs);
    if(ps) ID3D11PixelShader_Release(ps);
    if(cs) ID3D11ComputeShader_Release(cs);
  }
  fclose(list);ID3D11DeviceContext_ClearState(ctx);
  if(event) ID3D11Query_Release(event);
  if(args) ID3D11Buffer_Release(args);
  if(rtv) ID3D11RenderTargetView_Release(rtv);
  if(target) ID3D11Texture2D_Release(target);
  ID3D11DeviceContext_Release(ctx);ID3D11Device_Release(d);
  fprintf(stderr,"RESULT total=%u failed=%u\n",total,failed);
  return failed?1:0;
}
