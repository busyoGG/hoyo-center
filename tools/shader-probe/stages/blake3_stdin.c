/* Offline hash helper; stdin bytes only. Requires system libblake3 headers. */
#include <blake3.h>
#include <stdio.h>
int main(void) {
  blake3_hasher h; unsigned char in[4096],out[BLAKE3_OUT_LEN]; size_t n;
  blake3_hasher_init(&h);
  while ((n=fread(in,1,sizeof(in),stdin))) blake3_hasher_update(&h,in,n);
  if(ferror(stdin)) return 1;
  blake3_hasher_finalize(&h,out,sizeof(out));
  for(size_t i=0;i<sizeof(out);i++) printf("%02x",out[i]);
  puts(""); return 0;
}
