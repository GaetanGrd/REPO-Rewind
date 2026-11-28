#!/usr/bin/env python3
"""Embed assets/rewind.ico as a reproducible Windows x64 COFF resource.

Uses only the Python standard library. The generated .syso is consumed by Go's
Windows linker; Python is not required to build the checked-in source tree.
"""
from pathlib import Path
import struct

ROOT = Path(__file__).resolve().parents[1]
source = (ROOT / 'assets' / 'rewind.ico').read_bytes()
reserved, kind, count = struct.unpack_from('<HHH', source)
if reserved != 0 or kind != 1 or not 1 <= count <= 255 or len(source) < 6 + 16 * count:
    raise ValueError('Invalid ICO directory')

# RT_ICON image resources; RT_GROUP_ICON points to all of the sizes.
images = []
group = bytearray(struct.pack('<HHH', 0, 1, count))
for i in range(count):
    w, h, colors, zero, planes, bits, size, offset = struct.unpack_from('<BBBBHHII', source, 6 + 16 * i)
    if not size or offset < 6 + 16 * count or offset + size > len(source):
        raise ValueError('Invalid ICO image offset')
    images.append(source[offset:offset + size])
    group.extend(struct.pack('<BBBBHHIH', w, h, colors, zero, planes, bits, size, i + 1))

# A resource directory consists of type -> ID -> language -> data entry.
data = bytearray()
relocations = []

def align4():
    data.extend(b'\0' * (-len(data) % 4))

def directory(ids):
    start = len(data)
    data.extend(struct.pack('<IIHHHH', 0, 0, 0, 0, 0, len(ids)))
    for id_ in ids:
        data.extend(struct.pack('<II', id_, 0))
    return start

def point(directory_offset, index, target, is_directory):
    struct.pack_into('<I', data, directory_offset + 16 + index * 8 + 4,
                     target | (0x80000000 if is_directory else 0))

root = directory([3, 14])  # RT_ICON, RT_GROUP_ICON
icon_dir = directory(list(range(1, count + 1)))
group_dir = directory([1])
point(root, 0, icon_dir, True)
point(root, 1, group_dir, True)
leaves = []
for parent, index, payload in [(icon_dir, i, image) for i, image in enumerate(images)] + [(group_dir, 0, bytes(group))]:
    language = directory([0x0409])
    point(parent, index, language, True)
    leaves.append((language, payload))
for language, payload in leaves:
    leaf = len(data)
    point(language, 0, leaf, False)
    data.extend(struct.pack('<IIII', 0, len(payload), 0, 0))
    relocations.append((leaf, payload))
for leaf, payload in relocations:
    align4()
    struct.pack_into('<I', data, leaf, len(data))  # addend relative to .rsrc
    data.extend(payload)
align4()

# A single .rsrc section, one section symbol, and IMAGE_REL_AMD64_ADDR32NB
# relocations. Go adds the section RVA at link time.
raw_offset = 20 + 40
reloc_offset = raw_offset + len(data)
sym_offset = reloc_offset + 10 * len(relocations)
header = struct.pack('<HHIIIHH', 0x8664, 1, 0, sym_offset, 2, 0, 0)
section = struct.pack('<8sIIIIIIHHI', b'.rsrc\0\0\0', 0, 0, len(data), raw_offset,
                      reloc_offset, 0, len(relocations), 0, 0x40300040)
relocs = b''.join(struct.pack('<IIH', leaf, 0, 3) for leaf, _ in relocations)
symbol = struct.pack('<8sIhHBB', b'.rsrc\0\0\0', 0, 1, 0, 3, 1)
aux = struct.pack('<IHHIhBBH', len(data), len(relocations), 0, 0, 0, 0, 0, 0)
out = ROOT / 'icon_windows_amd64.syso'
out.write_bytes(header + section + data + relocs + symbol + aux + struct.pack('<I', 4))
print(out.name)
