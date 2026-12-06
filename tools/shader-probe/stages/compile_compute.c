// Research subsets only: metadata and engine-source-proven compute root layouts.
#define COBJMACROS
#include <windows.h>
#include <d3d12.h>
#include <d3dcommon.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <initguid.h>

typedef HRESULT (WINAPI *create_device_fn)(IUnknown*,D3D_FEATURE_LEVEL,REFIID,void**);
typedef HRESULT (WINAPI *serialize_fn)(const D3D12_ROOT_SIGNATURE_DESC*,D3D_ROOT_SIGNATURE_VERSION,ID3DBlob**,ID3DBlob**);
typedef HRESULT (WINAPI *deserialize_fn)(const void*,SIZE_T,REFIID,void**);

static HRESULT make_root(ID3D12Device *device, serialize_fn serialize, unsigned srvs, unsigned cbvs, unsigned samplers, unsigned uavs, ID3D12RootSignature **root) {
 // Exact engine table order: stage SRV+CBV, sampler, then trailing UAV.
 // No extra masks or static samplers in the currently admitted inputs.
 D3D12_DESCRIPTOR_RANGE ranges[4]={0};
 D3D12_ROOT_PARAMETER parameters[3]={0};
 unsigned nr=0,np=0,start=0;
 if(srvs){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_SRV;ranges[nr].NumDescriptors=srvs;nr++;}
 if(cbvs){ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_CBV;ranges[nr].NumDescriptors=cbvs;ranges[nr].OffsetInDescriptorsFromTableStart=srvs;nr++;}
 if(nr){parameters[np].DescriptorTable.NumDescriptorRanges=nr;parameters[np].DescriptorTable.pDescriptorRanges=ranges;np++;}
 if(samplers){
  start=nr;ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_SAMPLER;ranges[nr].NumDescriptors=samplers;
  ranges[nr].OffsetInDescriptorsFromTableStart=D3D12_DESCRIPTOR_RANGE_OFFSET_APPEND;nr++;
  parameters[np].DescriptorTable.NumDescriptorRanges=1;parameters[np].DescriptorTable.pDescriptorRanges=&ranges[start];np++;
 }
 if(uavs){
  start=nr;ranges[nr].RangeType=D3D12_DESCRIPTOR_RANGE_TYPE_UAV;ranges[nr].NumDescriptors=uavs;
  ranges[nr].OffsetInDescriptorsFromTableStart=D3D12_DESCRIPTOR_RANGE_OFFSET_APPEND;nr++;
  parameters[np].DescriptorTable.NumDescriptorRanges=1;parameters[np].DescriptorTable.pDescriptorRanges=&ranges[start];np++;
 }
 // Zero-valued type and visibility are DESCRIPTOR_TABLE and ALL.
 D3D12_ROOT_SIGNATURE_DESC desc={0};desc.NumParameters=np;desc.pParameters=np?parameters:NULL;
 ID3DBlob *blob=NULL,*error=NULL;
 HRESULT hr=serialize(&desc,D3D_ROOT_SIGNATURE_VERSION_1,&blob,&error);
 if(error){fwrite(ID3D10Blob_GetBufferPointer(error),1,ID3D10Blob_GetBufferSize(error),stderr);ID3D10Blob_Release(error);}
 if(FAILED(hr))return hr;
 hr=ID3D12Device_CreateRootSignature(device,0,ID3D10Blob_GetBufferPointer(blob),ID3D10Blob_GetBufferSize(blob),&IID_ID3D12RootSignature,(void**)root);
 ID3D10Blob_Release(blob);return hr;
}

static HRESULT root_from_blob(ID3D12Device *device, serialize_fn serialize, deserialize_fn deser, const char *path, ID3D12RootSignature **root){
 FILE *f=fopen(path,"rb");if(!f)return E_FAIL;
 fseek(f,0,SEEK_END);long n=ftell(f);rewind(f);void *blob=n>0?malloc((size_t)n):NULL;
 if(!blob||fread(blob,1,n,f)!=(size_t)n){fclose(f);free(blob);fprintf(stderr,"RSDBG openfail %s\n",path);return E_FAIL;}
 fprintf(stderr,"RSDBG blob %s n=%ld\n",path,n);
 fclose(f);
 HRESULT hr=ID3D12Device_CreateRootSignature(device,0,blob,(SIZE_T)n,&IID_ID3D12RootSignature,(void**)root);
 free(blob);
 if(SUCCEEDED(hr))return hr;
 blob=malloc((size_t)n);if(!blob)return E_OUTOFMEMORY;
 {FILE *rf=fopen(path,"rb");if(!rf){free(blob);return E_FAIL;}if(fread(blob,1,n,rf)!=(size_t)n){fclose(rf);free(blob);return E_FAIL;}fclose(rf);}
 ID3D12RootSignatureDeserializer *d=NULL;
 const D3D12_ROOT_SIGNATURE_DESC *desc=NULL;
 hr=deser?deser(blob,(SIZE_T)n,&IID_ID3D12RootSignatureDeserializer,(void**)&d):E_FAIL;
 if(SUCCEEDED(hr)&&d)desc=ID3D12RootSignatureDeserializer_GetRootSignatureDesc(d);
 free(blob);
 if(!desc)return FAILED(hr)?hr:E_FAIL;
 D3D12_ROOT_SIGNATURE_DESC patched=*desc;
 patched.Flags|=D3D12_ROOT_SIGNATURE_FLAG_ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT;
 ID3DBlob *out=NULL,*err=NULL;
 hr=serialize(&patched,D3D_ROOT_SIGNATURE_VERSION_1,&out,&err);
 if(err)ID3D10Blob_Release(err);
 if(SUCCEEDED(hr))hr=ID3D12Device_CreateRootSignature(device,0,ID3D10Blob_GetBufferPointer(out),ID3D10Blob_GetBufferSize(out),&IID_ID3D12RootSignature,(void**)root);
 if(out)ID3D10Blob_Release(out);
 if(d)ID3D12RootSignatureDeserializer_Release(d);
 return hr;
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
 FILE *list=fopen(argv[1],"r");if(!list)return 6;char line[1024];unsigned total=0,failed=0;
 while(fgets(line,sizeof(line),list)){
  line[strcspn(line,"\r\n")]=0;char *path=line;unsigned srvs=0,cbvs=0,samplers=0,uavs=0;const char *rs_path=NULL;
  if(strncmp(line,"rs=",3)==0){char *rp=line+3;char *sp=strchr(rp,(int)32);if(!sp)return 6;*sp=0;rs_path=rp;path=sp+1;}
  if(strncmp(line,"uav=",4)==0){int used=0;if(sscanf(line,"uav=%u %n",&uavs,&used)!=1||!used||uavs==0||uavs>63)return 6;path=line+used;}
  if(strncmp(line,"root=",5)==0){
   int used=0;
   if(sscanf(line,"root=%u,%u,%u,%u %n",&srvs,&cbvs,&samplers,&uavs,&used)!=4||!used||srvs>255||cbvs>255||samplers>255||uavs>63)return 6;
   path=line+used;
  }
  ID3D12RootSignature *root=NULL;
  if(rs_path)hr=root_from_blob(device,serialize,deser,rs_path,&root);else hr=make_root(device,serialize,srvs,cbvs,samplers,uavs,&root);
  if(FAILED(hr)){fprintf(stderr,"ROOT_FAIL %08lx\n",hr);return 5;}
  FILE *input=fopen(path,"rb");if(!input)return 6;
  fseek(input,0,SEEK_END);long n=ftell(input);rewind(input);void *code=n>0?malloc(n):NULL;
  if(!code||fread(code,1,n,input)!=(size_t)n){fclose(input);return 6;}fclose(input);
  D3D12_COMPUTE_PIPELINE_STATE_DESC pso={0};pso.pRootSignature=root;pso.CS.pShaderBytecode=code;pso.CS.BytecodeLength=n;
  ID3D12PipelineState *pipeline=NULL;
  hr=ID3D12Device_CreateComputePipelineState(device,&pso,&IID_ID3D12PipelineState,(void**)&pipeline);
  total++;failed+=FAILED(hr);fprintf(stderr,"COMPUTE %u %s hr=%08lx uav=%u %s\n",total,SUCCEEDED(hr)?"PSO_CREATED":"FAIL",hr,uavs,path);
  if(pipeline)ID3D12PipelineState_Release(pipeline);
  ID3D12RootSignature_Release(root);free(code);
 }
 fclose(list);hr=ID3D12Device_GetDeviceRemovedReason(device);if(FAILED(hr))failed++;
 ID3D12Device_Release(device);
 fprintf(stderr,"RESULT total=%u failed=%u\n",total,failed);return failed?1:0;
}
