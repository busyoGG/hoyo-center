#!/usr/bin/env python3
"""Watch only a named research service. Never kills a game or sets GPU controls."""
import argparse,json,subprocess,time
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('unit');p.add_argument('output',type=Path);a=p.parse_args()
def mem():
 return {k:int(v.split()[0]) for k,v in (line.split(':',1) for line in Path('/proc/meminfo').read_text().splitlines())}
baseline=mem();limit=baseline.get('GPUActive',0)+2*1024*1024
with a.output.open('w') as f:
 for _ in range(1200):
  m=mem();state=subprocess.run(['systemctl','--user','is-active',a.unit],capture_output=True,text=True).stdout.strip()
  danger=m['MemAvailable']<6*1024*1024 or m.get('GPUActive',0)>limit
  f.write(json.dumps(dict(time=time.time(),state=state,available_kib=m['MemAvailable'],gpu_active_kib=m.get('GPUActive'),gpu_reclaim_kib=m.get('GPUReclaim'),stop=danger))+'\n');f.flush()
  if state not in ('active','activating'):break
  if danger:
   subprocess.run(['systemctl','--user','stop',a.unit],check=False)
   break
  time.sleep(0.5)
