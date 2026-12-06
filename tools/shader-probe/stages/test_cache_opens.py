import unittest
from audit_cache_opens import summarize


class CacheOpenTests(unittest.TestCase):
    def test_resumed_failed_and_readonly_are_distinct(self):
        prefix = '/t/mesa_shader_cache_sf/hash/RADV/hoyo_pairs.foz'
        lines = [
            f'42 openat(AT_FDCWD, "{prefix}", O_RDONLY <unfinished ...>\n',
            '99 openat(AT_FDCWD, "/t/radv_builtin_shaders/index", O_RDWR|O_CREAT, 0644) = 3\n',
            '42 <... openat resumed>) = 5\n',
            f'43 openat(AT_FDCWD, "{prefix}", O_RDONLY) = -1 ENOENT\n',
            f'44 openat(AT_FDCWD, "{prefix}", O_RDONLY <unfinished ...>\n',
        ]
        counts = summarize(lines)['counts']
        self.assertEqual(counts['mesa_shader_cache_sf/hash/RADV|readonly_library|readonly|success'], 1)
        self.assertEqual(counts['mesa_shader_cache_sf/hash/RADV|readonly_library|readonly|failed'], 1)
        self.assertEqual(counts['mesa_shader_cache_sf/hash/RADV|readonly_library|readonly|unresolved'], 1)
        self.assertEqual(counts['radv_builtin_shaders|other|writable|success'], 1)

    def test_other_paths_ignored(self):
        self.assertEqual(summarize(['1 openat(AT_FDCWD, "/etc/ld.so.cache", O_RDONLY) = 3'])['counts'], {})


if __name__ == '__main__':
    unittest.main()
