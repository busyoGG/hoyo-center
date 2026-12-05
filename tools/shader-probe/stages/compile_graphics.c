#include <initguid.h>
// Graphics PSO probe: rebuilds only runtime-observed states (RTV/DSV formats, layout, blend, cull, depth).
#define COBJMACROS
#include <windows.h>
#include <d3d12.h>
#include <d3dcommon.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef HRESULT (WINAPI *create_device_fn)(IUnknown*,D3D_FEATURE_LEVEL,REFIID,void**);
typedef HRESULT (WINAPI *deserialize_fn)(const void*,SIZE_T,REFIID,void**);
typedef HRESULT (WINAPI *serialize_fn)(const D3D12_ROOT_SIGNATURE_DESC*,D3D_ROOT_SIGNATURE_VERSION,ID3DBlob**,ID3DBlob**);

static DXGI_FORMAT g_rt[8]; static unsigned g_nrt; static DXGI_FORMAT g_ds=DXGI_FORMAT_UNKNOWN;
static unsigned g_samples=1;static int g_a2c, g_ibl;
static D3D12_PRIMITIVE_TOPOLOGY_TYPE g_tology=D3D12_PRIMITIVE_TOPOLOGY_TYPE_TRIANGLE;
static D3D12_RASTERIZER_DESC g_raster;
static D3D12_DEPTH_STENCIL_DESC g_depth={0};
static D3D12_RENDER_TARGET_BLEND_DESC g_blend[8]; static unsigned g_nblend;
static D3D12_INPUT_ELEMENT_DESC g_il[32];
static unsigned char g_desc[1024];static size_t g_desc_len; static unsigned g_nil;
static char g_sem[32][64];
static char g_rs_path[1024];

/* Exact engine root signature: the game serialized it and vkd3d-proton dumped it read-only. */
static deserialize_fn g_vdeser;
static HRESULT root_from_blob(ID3D12Device *device,serialize_fn serialize,deserialize_fn deser,const char *path,ID3D12RootSignature **root){
 FILE *f=fopen(path,"rb");if(!f)return E_FAIL;
 fseek(f,0,SEEK_END);long n=ftell(f);rewind(f);void *blob=n>0?malloc(n):NULL;
 if(!blob||fread(blob,1,n,f)!=(size_t)n){fclose(f);free(blob);return E_FAIL;}fclose(f);
 /* The captured blob is a serialized root signature; D3D12 takes it as-is, which keeps the
    game-side flags (input-assembler allowance included) exactly as the engine wrote them. */
 HRESULT hr=ID3D12Device_CreateRootSignature(device,0,blob,(SIZE_T)n,&IID_ID3D12RootSignature,(void**)root);
 free(blob);
 if(SUCCEEDED(hr))return hr;
 /* Fallback: rebuild from the legacy deserializer with the input-assembler flag added. */
 blob=malloc((size_t)n);if(!blob)return E_OUTOFMEMORY;
 {FILE *rf=fopen(path,"rb");if(!rf){free(blob);return E_FAIL;}if(fread(blob,1,n,rf)!=(size_t)n){fclose(rf);free(blob);return E_FAIL;}fclose(rf);}
 ID3D12RootSignatureDeserializer *d=NULL;
 const D3D12_ROOT_SIGNATURE_DESC *desc=NULL;
 hr=deser?deser(blob,(SIZE_T)n,&IID_ID3D12RootSignatureDeserializer,(void**)&d):E_FAIL;
 if(SUCCEEDED(hr)&&d)desc=ID3D12RootSignatureDeserializer_GetRootSignatureDesc(d);
 free(blob);
 if(!desc)return FAILED(hr)?hr:E_FAIL;
 /* D3D12 rejects any PSO with a non-empty input layout unless the root signature allows input assembly. */
 ID3DBlob *out=NULL,*err=NULL;
 D3D12_ROOT_SIGNATURE_DESC patched=*desc;
 patched.Flags|=D3D12_ROOT_SIGNATURE_FLAG_ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT;
 hr=serialize(&patched,D3D_ROOT_SIGNATURE_VERSION_1,&out,&err);
 if(err)ID3D10Blob_Release(err);
 if(SUCCEEDED(hr))hr=ID3D12Device_CreateRootSignature(device,0,ID3D10Blob_GetBufferPointer(out),ID3D10Blob_GetBufferSize(out),&IID_ID3D12RootSignature,(void**)root);
 if(out)ID3D10Blob_Release(out);
 if(d)ID3D12RootSignatureDeserializer_Release(d);
 return hr;
}


static HRESULT make_root(ID3D12Device *device,serialize_fn serialize,unsigned srvs,unsigned cbvs,unsigned samplers,unsigned uavs,const char *dump,ID3D12RootSignature **root){
 D3D12_DESCRIPTOR_RANGE ranges[4]={0};
 D3D12_ROOT_PARAMETER parameters[4]={0};
 unsigned nr=0,np=0;
 if(srvs){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_SRV;ranges[nr].NumDescriptors=srvs;nr++;}
 if(cbvs){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_CBV;ranges[nr].NumDescriptors=cbvs;ranges[nr].OffsetInDescriptorsFromTableStart=srvs;nr++;}
 if(nr){parameters[np].DescriptorTable.NumDescriptorRanges=nr;parameters[np].DescriptorTable.pDescriptorRanges=ranges;np++;}
 if(samplers){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_SAMPLER;ranges[nr].NumDescriptors=samplers;parameters[np].DescriptorTable.NumDescriptorRanges=1;parameters[np].DescriptorTable.pDescriptorRanges=&ranges[nr];nr++;np++;}
 if(uavs){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_UAV;ranges[nr].NumDescriptors=uavs;parameters[np].DescriptorTable.NumDescriptorRanges=1;parameters[np].DescriptorTable.pDescriptorRanges=&ranges[nr];nr++;np++;}
 D3D12_ROOT_SIGNATURE_DESC desc={0};desc.NumParameters=np;desc.pParameters=np?parameters:NULL;
 desc.Flags=D3D12_ROOT_SIGNATURE_FLAG_ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT;
 ID3DBlob *blob=NULL,*error=NULL;
 HRESULT hr=serialize(&desc,D3D_ROOT_SIGNATURE_VERSION_1,&blob,&error);
 if(error){ID3D10Blob_Release(error);}
 if(FAILED(hr))return hr;
 if(dump&&*dump){
  FILE *df=fopen(dump,"wb");
  if(df){fwrite(ID3D10Blob_GetBufferPointer(blob),1,ID3D10Blob_GetBufferSize(blob),df);fclose(df);}
 }
 hr=ID3D12Device_CreateRootSignature(device,0,ID3D10Blob_GetBufferPointer(blob),ID3D10Blob_GetBufferSize(blob),&IID_ID3D12RootSignature,(void**)root);
 ID3D10Blob_Release(blob);return hr;
}

/* Enum translation: Vulkan values were captured read-only from the live pipeline; D3D12 needs its own numbering. */
static unsigned blend_factor(unsigned vk){static const unsigned t[]={1,2,3,4,9,10,5,6,7,8,11,16,17,18,19};return vk<15?t[vk]:0;}
static unsigned blend_op(unsigned vk){return vk+1;}
static unsigned cmp(unsigned vk){return vk+1;}
static unsigned cull(unsigned vk){return vk==0?1:(vk==1?2:3);}
static unsigned frontface(unsigned vk){return vk?1:0;}

static int load(const char *path,void **code,long *n){
 FILE *f=fopen(path,"rb");if(!f)return 0;
 fseek(f,0,SEEK_END);*n=ftell(f);rewind(f);
 *code=*n>0?malloc(*n):NULL;
 if(!*code||fread(*code,1,*n,f)!=(size_t)*n){fclose(f);return 0;}
 fclose(f);return 1;
}

int main(int argc,char**argv){
 if(argc!=2)return 2;
 HMODULE module=LoadLibraryA("d3d12.dll");if(!module)return 3;
 create_device_fn create=(create_device_fn)GetProcAddress(module,"D3D12CreateDevice");
 serialize_fn serialize=(serialize_fn)GetProcAddress(module,"D3D12SerializeRootSignature");
 deserialize_fn deser=(deserialize_fn)GetProcAddress(module,"D3D12CreateRootSignatureDeserializer");
 if(!create||!serialize)return 3;
 ID3D12Device *device=NULL;HRESULT hr=create(NULL,D3D_FEATURE_LEVEL_11_0,&IID_ID3D12Device,(void**)&device);
 if(FAILED(hr)){fprintf(stderr,"DEVICE_FAIL %08lx\n",hr);return 4;}
 FILE *list=fopen(argv[1],"r");if(!list)return 6;char line[4096];unsigned total=0,failed=0;
 while(fgets(line,sizeof(line),list)){
  line[strcspn(line,"\r\n")]=0;
  if(!line[0]||line[0]=='#')continue;
  char *vs=NULL,*ps=NULL;const char *rswrite=NULL;unsigned srvs=0,cbvs=0,samplers=0,uavs=0;
  g_desc_len=0;g_nrt=0;g_ds=DXGI_FORMAT_UNKNOWN;g_samples=1;g_nil=0;g_nblend=0;g_a2c=0;g_ibl=0;
  memset(&g_raster,0,sizeof(g_raster));g_raster.FillMode=D3D12_FILL_MODE_SOLID;g_raster.CullMode=D3D12_CULL_MODE_NONE;g_raster.FrontCounterClockwise=0;g_raster.DepthClipEnable=1;
  memset(&g_depth,0,sizeof(g_depth));g_depth.DepthEnable=1;g_depth.DepthWriteMask=D3D12_DEPTH_WRITE_MASK_ALL;g_depth.DepthFunc=D3D12_COMPARISON_FUNC_LESS;g_depth.StencilEnable=0;
  for(char *tok=strtok(line,";");tok;tok=strtok(NULL,";")){
   if(!strncmp(tok,"rt=",3)){char*s=tok+3;while(*s&&g_nrt<8){g_rt[g_nrt++]=(DXGI_FORMAT)strtoul(s,&s,10);if(*s==',')s++;}}
   else if(!strncmp(tok,"ds=",3))g_ds=(DXGI_FORMAT)strtoul(tok+3,NULL,10);
   else if(!strncmp(tok,"samples=",8))g_samples=strtoul(tok+8,NULL,10);
   else if(!strncmp(tok,"cull=",5))g_raster.CullMode=(D3D12_CULL_MODE)cull(strtoul(tok+5,NULL,10));
   else if(!strncmp(tok,"front=",6))g_raster.FrontCounterClockwise=frontface(strtoul(tok+6,NULL,10));
   else if(!strncmp(tok,"dt=",3))g_depth.DepthEnable=strtoul(tok+3,NULL,10)!=0;
   else if(!strncmp(tok,"dw=",3))g_depth.DepthWriteMask=strtoul(tok+3,NULL,10)?D3D12_DEPTH_WRITE_MASK_ALL:D3D12_DEPTH_WRITE_MASK_ZERO;
   else if(!strncmp(tok,"dcmp=",5))g_depth.DepthFunc=(D3D12_COMPARISON_FUNC)cmp(strtoul(tok+5,NULL,10));
   else if(!strncmp(tok,"blend=",6)){
    /* One token carries every render target: groups of eight numbers, one group per RT. */
    char*s=tok+6;
    while(*s&&g_nblend<8){
     unsigned v[8]={0};int i=0;
     while(*s&&i<8){v[i++]=(unsigned)strtoul(s,&s,10);if(*s==',')s++;}
     if(i<8)break;
     D3D12_RENDER_TARGET_BLEND_DESC*b=&g_blend[g_nblend++];b->BlendEnable=v[0]!=0;
     b->SrcBlend=(D3D12_BLEND)blend_factor(v[1]);b->DestBlend=(D3D12_BLEND)blend_factor(v[2]);b->BlendOp=(D3D12_BLEND_OP)blend_op(v[3]);
     b->SrcBlendAlpha=(D3D12_BLEND)blend_factor(v[4]);b->DestBlendAlpha=(D3D12_BLEND)blend_factor(v[5]);b->BlendOpAlpha=(D3D12_BLEND_OP)blend_op(v[6]);
     b->RenderTargetWriteMask=(UINT8)v[7];
    }
   }
   else if(!strncmp(tok,"il=",3)){
    char*s=tok+3;
    while(*s&&g_nil<32){
     char name[64]={0};int k=0;while(*s&&*s!=','&&*s!=':'&&k<63)name[k++]=*s++;
     unsigned idx=0,fmt=0,slot=0,off=0;
     if(*s==':')s++;
     idx=(unsigned)strtoul(s,&s,10);if(*s==':')s++;
     fmt=(unsigned)strtoul(s,&s,10);if(*s==':')s++;
     slot=(unsigned)strtoul(s,&s,10);if(*s==':')s++;
     off=(unsigned)strtoul(s,&s,10);
     unsigned cls=0,rate=0;if(*s==':'){s++;cls=(unsigned)strtoul(s,&s,10);if(*s==':'){s++;rate=(unsigned)strtoul(s,&s,10);}}
     if(*s==',')s++;
     strncpy(g_sem[g_nil],name,63);
     D3D12_INPUT_ELEMENT_DESC*e=&g_il[g_nil++];
     e->SemanticName=g_sem[g_nil-1];e->SemanticIndex=idx;e->Format=(DXGI_FORMAT)fmt;e->InputSlot=slot;e->AlignedByteOffset=off;
     e->InputSlotClass=(D3D12_INPUT_CLASSIFICATION)cls;e->InstanceDataStepRate=rate;
    }
   }
   else if(!strncmp(tok,"topo=",5))g_tology=(D3D12_PRIMITIVE_TOPOLOGY_TYPE)strtoul(tok+5,NULL,10);
   else if(!strncmp(tok,"a2c=",4))g_a2c=strtoul(tok+4,NULL,10)!=0;
   else if(!strncmp(tok,"ibl=",4))g_ibl=strtoul(tok+4,NULL,10)!=0;
   else if(!strncmp(tok,"st=",3)){
    unsigned v[11]={0};int i=0;char*s2=tok+3;while(*s2&&i<11){v[i++]=(unsigned)strtoul(s2,&s2,10);if(*s2==(char)58)s2++;}
    if(i==11){g_depth.StencilEnable=v[0]!=0;g_depth.StencilReadMask=(UINT8)v[1];g_depth.StencilWriteMask=(UINT8)v[2];
     g_depth.FrontFace.StencilFailOp=(D3D12_STENCIL_OP)v[3];g_depth.FrontFace.StencilDepthFailOp=(D3D12_STENCIL_OP)v[4];
     g_depth.FrontFace.StencilPassOp=(D3D12_STENCIL_OP)v[5];g_depth.FrontFace.StencilFunc=(D3D12_COMPARISON_FUNC)v[6];
     g_depth.BackFace.StencilFailOp=(D3D12_STENCIL_OP)v[7];g_depth.BackFace.StencilDepthFailOp=(D3D12_STENCIL_OP)v[8];
     g_depth.BackFace.StencilPassOp=(D3D12_STENCIL_OP)v[9];g_depth.BackFace.StencilFunc=(D3D12_COMPARISON_FUNC)v[10];}
   }
   else if(!strncmp(tok,"rs=",3))strncpy(g_rs_path,tok+3,sizeof(g_rs_path)-1);
   else if(!strncmp(tok,"root=",5)){sscanf(tok+5,"%u,%u,%u,%u",&srvs,&cbvs,&samplers,&uavs);}
   else if(!strncmp(tok,"rswrite=",8))rswrite=tok+8;
   else if(!strncmp(tok,"desc=",5)){const char*h=tok+5;size_t k=0;g_desc_len=0;while(h[0]&&h[1]&&k<sizeof g_desc){unsigned hi=(unsigned)(h[0]>96?h[0]-87:(h[0]>64?h[0]-55:h[0]-48));unsigned lo=(unsigned)(h[1]>96?h[1]-87:(h[1]>64?h[1]-55:h[1]-48));g_desc[k++]=(unsigned char)(hi*16+lo);h+=2;}g_desc_len=k;}
   else if(!strncmp(tok,"vs=",3))vs=tok+3;
   else if(!strncmp(tok,"ps=",3))ps=tok+3;
  }
  if(!vs||!ps){failed++;fprintf(stderr,"GRAPHICS SKIP missing-shader\n");continue;}
  ID3D12RootSignature *root=NULL;
  if(g_rs_path[0])hr=root_from_blob(device,serialize,deser,g_rs_path,&root);
  else hr=make_root(device,serialize,srvs,cbvs,samplers,uavs,rswrite,&root);
  if(FAILED(hr)){fprintf(stderr,"ROOT_FAIL %08lx\n",hr);return 5;}
  void *vcode=NULL,*pcode=NULL;long vn=0,pn=0;
  if(!load(vs,&vcode,&vn)||!load(ps,&pcode,&pn)){failed++;fprintf(stderr,"GRAPHICS SKIP unreadable\n");continue;}
  D3D12_GRAPHICS_PIPELINE_STATE_DESC d={0};
  
  d.BlendState.AlphaToCoverageEnable=g_a2c?TRUE:FALSE;d.BlendState.IndependentBlendEnable=(g_ibl||g_nblend>1)?TRUE:FALSE;
  for(unsigned i=0;i<8;i++)d.BlendState.RenderTarget[i]=(i<g_nblend)?g_blend[i]:(D3D12_RENDER_TARGET_BLEND_DESC){0,D3D12_BLEND_ZERO,D3D12_BLEND_ZERO,D3D12_BLEND_OP_ADD,D3D12_BLEND_ZERO,D3D12_BLEND_ZERO,D3D12_BLEND_OP_ADD,0xF};
  d.SampleMask=UINT_MAX;d.RasterizerState=g_raster;d.DepthStencilState=g_depth;
  
  d.IBStripCutValue=D3D12_INDEX_BUFFER_STRIP_CUT_VALUE_DISABLED;d.PrimitiveTopologyType=g_tology;
  d.NumRenderTargets=g_nrt;for(unsigned i=0;i<g_nrt;i++)d.RTVFormats[i]=g_rt[i];
  d.DSVFormat=g_ds;d.SampleDesc.Count=g_samples;d.SampleDesc.Quality=0;d.NodeMask=0;d.Flags=D3D12_PIPELINE_STATE_FLAG_NONE;
  /* desc= carries the whole pipeline desc (pointer fields zeroed) so every field
     feeding the vkd3d-proton cache key is reproduced exactly. */
  if(g_desc_len==sizeof d)memcpy(&d,g_desc,sizeof d);
  d.pRootSignature=root;d.VS.pShaderBytecode=vcode;d.VS.BytecodeLength=vn;d.PS.pShaderBytecode=pcode;d.PS.BytecodeLength=pn;
  d.InputLayout.pInputElementDescs=g_nil?g_il:NULL;d.InputLayout.NumElements=g_nil;
  ID3D12PipelineState *pipeline=NULL;
  hr=ID3D12Device_CreateGraphicsPipelineState(device,&d,&IID_ID3D12PipelineState,(void**)&pipeline);
  total++;failed+=FAILED(hr);
  fprintf(stderr,"GRAPHICS %u %s hr=%08lx rt=%u ds=%u il=%u %s\n",total,SUCCEEDED(hr)?"PSO_CREATED":"FAIL",hr,g_nrt,(unsigned)g_ds,g_nil,vs);
  if(pipeline)ID3D12PipelineState_Release(pipeline);
  ID3D12RootSignature_Release(root);free(vcode);free(pcode);
 }
 fclose(list);hr=ID3D12Device_GetDeviceRemovedReason(device);if(FAILED(hr))failed++;
 ID3D12Device_Release(device);
 fprintf(stderr,"RESULT total=%u failed=%u\n",total,failed);return failed?1:0;
}
