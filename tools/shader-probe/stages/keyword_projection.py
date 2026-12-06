"""Match stage-local selections using explicit serialized keyword masks."""

def joint_keywords(left, right, left_mask, right_mask):
    if left_mask is None or right_mask is None:
        raise ValueError('Missing explicit stage keyword mask')
    a,b,ma,mb=map(set,(left,right,left_mask,right_mask))
    if len(a)!=len(left) or len(b)!=len(right) or len(ma)!=len(left_mask) or len(mb)!=len(right_mask):
        raise ValueError('Duplicate keyword index')
    if any(not isinstance(i,int) or i<0 or i>65535 for s in (a,b,ma,mb) for i in s):
        raise ValueError('Invalid keyword index')
    if not a<=ma or not b<=mb: raise ValueError('Keyword outside explicit stage mask')
    union=a|b
    if union&ma!=a or union&mb!=b: return None
    return tuple(sorted(union))
