"""Decode observed HYG tail bounds; opaque fields are not PSO metadata."""
import struct

def decode_tail(data):
    pos = 0
    def word():
        nonlocal pos
        if pos+4 > len(data): raise ValueError('Truncated tail')
        value = struct.unpack_from('<I', data, pos)[0]
        pos += 4
        return value
    count = word()
    if count > 16: raise ValueError('Dictionary quota')
    dictionaries = []
    for _ in range(count):
        length = word()
        if length > 1024*1024 or pos+length > len(data): raise ValueError('Dictionary bounds')
        dictionaries.append(data[pos:pos+length])
        pos = (pos+length+3) & ~3
    opaque = [word() for _ in range(11)]
    if opaque[:5] != [1,0,1,1,1] or opaque[9] != 1 or opaque[10] not in (1,2,3):
        raise ValueError('Unknown opaque prefix')
    count = word()
    if count > (len(data)-pos)//12: raise ValueError('Dependency bounds')
    dependencies = [(word(), word(), word()) for _ in range(count)]
    if word() != 0 or word() != 1 or pos != len(data): raise ValueError('Unknown end fields')
    return dict(dictionaries=dictionaries, opaque=opaque, dependencies=dependencies, remaining=0)
