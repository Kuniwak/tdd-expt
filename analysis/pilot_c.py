# Pilot c (DR-135, G156, DR-138): per cell, the median over the 5 trials of the
# median per-test share of the body, and its Spearman correlation with the
# ratings of runs/pilot-c/rating/ratings.tsv. Writes pc-rows.json and
# pc-cells.json beside this script's output directory (argv[1], default .).
import json,csv,statistics as st,sys
base='/Users/kuniwak/Documents/tdd-expt/runs/pilot-c'
key={}
for r in csv.DictReader(open(base+'/key.tsv'),delimiter='\t'):
    key[r['cell']]=(r['design'],int(r['stage']))
rat={}
for l in open(base+'/rating/ratings.tsv'):
    if l.startswith('#') or l.startswith('cell\t'): continue
    f=l.rstrip('\n').split('\t'); rat[f[0]]=f
def rank(x):
    s=sorted(range(len(x)),key=lambda i:x[i]); r=[0]*len(x); i=0
    while i<len(x):
        j=i
        while j+1<len(x) and x[s[j+1]]==x[s[i]]: j+=1
        for k in range(i,j+1): r[s[k]]=(i+j)/2+1
        i=j+1
    return r
def sp(a,b):
    ra,rb=rank(a),rank(b); ma,mb=st.mean(ra),st.mean(rb)
    num=sum((x-ma)*(y-mb) for x,y in zip(ra,rb)); den=(sum((x-ma)**2 for x in ra)*sum((y-mb)**2 for y in rb))**.5
    return num/den
rows=[]
for rep in range(1,6):
  for d in 'RXA':
    rec=f'{base}/records/rep{rep}/{d}/attempt1'
    pt={json.loads(l)['stage']:json.loads(l) for l in open(rec+'/pertest.jsonl')}
    tb={json.loads(l)['stage']:json.loads(l) for l in open(rec+'/testability.jsonl')}
    for s in (11,15,20):
        p=pt[s]['summary']; t=tb[s]
        rows.append(dict(rep=rep,design=d,stage=s,tests=p['tests'],bmed=p['branch_share_median'],smed=p['statement_share_median'],
          bcov=t['branches_covered']/t['branches_total'],btot=t['branches_total'],wall=t['agent_wall_s'],cost=t['reported_cost'],
          frag=(t['fragile_broken'],t['fragile_passing']+t['fragile_broken']) if 'fragile_passing' in t else None,
          qual=(t['quality_agreed'],t['quality_judged'])))
out=sys.argv[1] if len(sys.argv)>1 else '.'
json.dump(rows,open(out+'/pc-rows.json','w'))
cells=[]
for c in sorted(key,key=lambda c:int(c[4:])):
    d,s=key[c]; rs=[r for r in rows if r['design']==d and r['stage']==s]
    cells.append(dict(cell=c,design=d,stage=s,split=int(rat[c][1]),post=int(rat[c][2]),fit=int(rat[c][4]),
      bmed=st.median(r['bmed'] for r in rs),smed=st.median(r['smed'] for r in rs),tests=st.median(r['tests'] for r in rs),
      bmeds=[round(r['bmed'],3) for r in rs],btot=st.median(r['btot'] for r in rs)))
json.dump(cells,open(out+'/pc-cells.json','w'),ensure_ascii=False)
print('cell design stage split post fit | median per-test branch share (5 reps) | stmt | tests | branches total')
for c in cells: print(c['cell'],c['design'],c['stage'],c['split'],c['post'],c['fit'],'|',round(c['bmed'],3),c['bmeds'],'|',round(c['smed'],3),'|',c['tests'],'|',c['btot'])
for ax in ('split','post','fit'):
    for q in ('bmed','smed'):
        print(ax,q,round(sp([c[ax] for c in cells],[c[q] for c in cells]),3))
