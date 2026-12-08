"""Research-only scalar model of HYG non-strict keyword score; not pairing proof.

Static evidence: 0x1806cac80 POPCNT path and return at 0x1806cb0e7.
Does not model keyword-space conversion, exclusion lists, or runtime settings.
"""

def keyword_score(request, candidate, width):
    if type(width) is not int or width < 0:
        raise ValueError("invalid keyword width")
    for value in (request, candidate):
        if type(value) is not int or value < 0 or value.bit_length() > width:
            raise ValueError("keyword bits outside declared width")
    return (request & candidate).bit_count() - 16 * (candidate & ~request).bit_count()
