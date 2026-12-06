// Research-only extractor. Output is written to the current working directory.
using AnimeStudio;
using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Runtime.InteropServices;

class ProbeLogger : ILogger
{
    public int Errors;
    public void Log(LoggerEvent kind, string message)
    {
        if (kind != LoggerEvent.Error) return;
        Errors++;
        Console.Error.WriteLine(message);
    }
}

class Extract
{
    static readonly HashSet<string> Seen = new();
    static int objects, shaders, compute, containers;
    [DllImport("libzstd.so.1")] static extern nuint ZSTD_findFrameCompressedSize(byte[] src, nuint size);
    [DllImport("libzstd.so.1")] static extern ulong ZSTD_getFrameContentSize(byte[] src, nuint size);
    [DllImport("libzstd.so.1")] static extern uint ZSTD_isError(nuint code);
    [DllImport("libzstd.so.1")] static extern uint ZSTD_getDictID_fromFrame(byte[] src, nuint size);
    [DllImport("liblz4.so.1")] static extern int LZ4_decompress_safe(byte[] src, byte[] dst, int packed, int size);
    [DllImport("liblz4.so.1")] static extern int LZ4_decompress_safe_usingDict(byte[] src, byte[] dst, int packed, int size, byte[] dictionary, int dictionarySize);
    static int ScanZstdFrames(byte[] data, string source) {
        int frames = 0;
        var dictionaries = new Dictionary<uint, byte[]>();
        for (int d = 4; d + 8 <= data.Length; d += 4) {
            if (BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(d)) != 0xEC30A437) continue;
            int length = unchecked((int)BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(d - 4)));
            if (length >= 8 && length <= data.Length - d) dictionaries[BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(d + 4))] = data.AsSpan(d, length).ToArray();
        }
        for (int p = 0; p + 16 <= data.Length; p++) {
            if (BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p)) != 0xFD2FB528) continue;
            byte[] tail = data.AsSpan(p).ToArray();
            nuint packed = ZSTD_findFrameCompressedSize(tail, (nuint)tail.Length);
            if (ZSTD_isError(packed) != 0 || packed < 8 || packed > (nuint)tail.Length) continue;
            ulong size = ZSTD_getFrameContentSize(tail, packed);
            if (size == 0 || size > 256UL * 1024 * 1024) continue;
            try {
                using var decoder = new ZstdSharp.Decompressor();
                uint dictionaryId = ZSTD_getDictID_fromFrame(tail, packed);
                if (dictionaryId != 0 && dictionaries.TryGetValue(dictionaryId, out var dictionary)) decoder.LoadDictionary(dictionary);
                byte[] bytes = new byte[(int)size];
                int wrote = decoder.Unwrap(tail.AsSpan(0, (int)packed), bytes);
                if (wrote != (int)size) throw new InvalidDataException("Zstd frame length mismatch");
                Scan(bytes, source + "|zstd-offset=" + p);
                frames++;
                p += (int)packed - 1;
            } catch (Exception e) { Console.Error.WriteLine("FRAME_REJECTED " + source + " " + e.Message); }
        }
        return frames;
    }

    // Disabled: candidate dictionaries reproduced plausible but incorrect bytecode.
    // LZ4 output length is not dictionary provenance. Use explicit metadata readers.
    static bool ScanSrSegments(byte[] raw, string source) {
        throw new InvalidDataException("SR heuristic extraction disabled: use Stages.cs and explicit dictionary/program indices. Source: " + source);
    }

    // Fallback for SR Shader owners with empty inline code and external programs.
    // Require a complete platform-info tail and exact EOF, not a Shader name guess.
    static bool ScanSrExternal(byte[] raw, string source, Func<long,byte[]> resolve) {
        int U(int o) => checked((int)BinaryPrimitives.ReadUInt32LittleEndian(raw.AsSpan(o)));
        var tails=new List<(int start,int dict,int dictSize,int count,List<long> refs)>();
        for(int start=0;start+56<raw.Length;start+=4) {
            if (BinaryPrimitives.ReadUInt32LittleEndian(raw.AsSpan(start))!=1 || BinaryPrimitives.ReadUInt32LittleEndian(raw.AsSpan(start+4))!=4 || BinaryPrimitives.ReadUInt32LittleEndian(raw.AsSpan(start+8))!=1) continue;
            try {
                int p=start+12;var positions=new int[9];var sizes=new int[9];int[] widths={4,4,1,1,4,4,4,8,1};
                for(int j=0;j<9;j++) {
                    int count=U(p);p+=4;positions[j]=p;sizes[j]=count;
                    long end=p+(long)count*widths[j];if(end>raw.Length)throw new InvalidDataException();p=(int)end;
                    if(widths[j]==1)p=(p+3)&~3;
                }
                if(sizes[0]!=sizes[1] || sizes[4]!=0 || sizes[5]!=0 || sizes[6]!=0 || sizes[7]!=0 || sizes[8]!=0) continue;
                for(int j=0;j<sizes[0];j++)if((long)U(positions[0]+j*4)+U(positions[1]+j*4)>sizes[2])throw new InvalidDataException();
                int refs=U(p);p+=4;
                if(refs!=sizes[0] || p+refs*12L>raw.Length)continue;
                var ids=new List<long>();for(int j=0;j<refs;j++){if(U(p)!=0)throw new InvalidDataException();ids.Add(BinaryPrimitives.ReadInt64LittleEndian(raw.AsSpan(p+4)));p+=12;}
                int dependencies=U(p);p+=4;if(p+12L*dependencies>raw.Length)continue;p+=dependencies*12;
                int textures=U(p);p+=4;if(textures!=0 || p+4!=raw.Length || U(p)>1)continue;
                tails.Add((start,positions[3],sizes[3],refs,ids));
            } catch(Exception e) when(e is InvalidDataException || e is ArgumentOutOfRangeException || e is OverflowException) { }
        }
        if(tails.Count!=1)return false;
        var tail=tails[0];byte[] dictionary=raw.AsSpan(tail.dict,tail.dictSize).ToArray();
        foreach(long id in tail.refs) {
            byte[] data=resolve(id);if(data.Length<12)throw new InvalidDataException("Short external Shader program");
            int packed=checked((int)BinaryPrimitives.ReadUInt32LittleEndian(data));int p=checked((4+packed+3)&~3);
            if(p+8!=data.Length)throw new InvalidDataException("External Shader program tail mismatch");
            int size=checked((int)BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p)));uint flag=BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p+4));
            if(size<1 || size>256*1024*1024 || flag>1)throw new InvalidDataException("External Shader program size/flag mismatch");
            byte[] code=new byte[size];
            if(flag==1) {if(LZ4_decompress_safe_usingDict(data.AsSpan(4,packed).ToArray(),code,packed,size,dictionary,dictionary.Length)!=size)throw new InvalidDataException("External Shader LZ4 decode failed");}
            else {if(packed!=size)throw new InvalidDataException("External Shader raw size mismatch");data.AsSpan(4,packed).CopyTo(code);}
            long before=containers;Scan(code,source+"|external="+id);if(before==containers)throw new InvalidDataException("External Shader has no valid DXBC");
        }
        Console.Error.WriteLine("SR_EXTERNAL_TAIL "+source+" programs="+tail.count+" offset="+tail.start);
        return true;
    }

    static void Scan(byte[] data, string source)
    {
        for (int p = 0; p + 32 <= data.Length; p++)
        {
            if (!data.AsSpan(p, 4).SequenceEqual("DXBC"u8)) continue;
            uint size = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + 24));
            uint count = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + 28));
            if (size < 32 || size > data.Length - p || count > (size - 32) / 4) continue;
            bool valid = true;
            int stage = -1;
            for (int k = 0; k < count; k++)
            {
                uint offset = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + 32 + k * 4));
                if (offset < 32 + count * 4 || offset > size - 8) { valid = false; break; }
                uint length = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + (int)offset + 4));
                if (length > size - offset - 8) { valid = false; break; }
                string tag = Encoding.ASCII.GetString(data, p + (int)offset, 4);
                if ((tag == "SHDR" || tag == "SHEX") && length >= 8)
                    stage = (int)(BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + (int)offset + 8)) >> 16);
                if (tag == "DXIL") {
                    int start = p + (int)offset + 8;
                    if (length < 24 || !data.AsSpan(start+8,4).SequenceEqual("DXIL"u8)) { valid=false; break; }
                    uint words=BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(start+4));
                    uint bitcodeOffset=BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(start+16));
                    uint bitcodeSize=BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(start+20));
                    if ((ulong)words*4 != length || bitcodeOffset<16 || (ulong)bitcodeOffset+8+bitcodeSize>length || bitcodeSize<4 ||
                        !data.AsSpan(start+8+(int)bitcodeOffset,4).SequenceEqual(new byte[]{0x42,0x43,0xc0,0xde})) { valid=false; break; }
                    stage=BinaryPrimitives.ReadUInt16LittleEndian(data.AsSpan(start+2));
                }

            }
            if (!valid || stage < 0 || stage > 5) continue;
            byte[] blob = data.AsSpan(p, (int)size).ToArray();
            string hash = Convert.ToHexStringLower(SHA256.HashData(blob));
            containers++;
            if (Seen.Add(hash))
            {
                File.WriteAllBytes(Path.Combine("dxbc", hash + ".dxbc"), blob);
                Console.WriteLine(JsonSerializer.Serialize(new { hash, size, stage, source }));
            }
            p += (int)size - 1;
        }
    }

    static int Main(string[] paths)
    {
        if (paths.Length == 0) { Console.Error.WriteLine("Pass .blk paths or --scan YuanShen_Data; run in a scratch output directory."); return 2; }
        GameType game = GameType.GI;
        if (paths.Length >= 2 && paths[0] == "--game") {
            if (!Enum.TryParse(paths[1], out game)) return 2;
            paths = paths.Skip(2).ToArray();
            if (paths.Length == 0) return 2;
        }
        if (paths.Length == 2 && paths[0] == "--list-file")
            paths = File.ReadAllLines(paths[1]).Where(p => !string.IsNullOrWhiteSpace(p)).ToArray();
        if (paths.Length == 0) return 2;
        bool scanMode = paths[0] == "--scan";
        if (scanMode)
        {
            if (paths.Length != 2) return 2;
            string root = Path.GetFullPath(paths[1]);
            string[] dirs = { Path.Combine(root, "StreamingAssets", "AssetBundles", "blocks"), Path.Combine(root, "Persistent", "AssetBundles", "blocks") };
            if (!Directory.Exists(dirs[0])) { Console.Error.WriteLine("Missing base AssetBundles/blocks directory."); return 2; }
            paths = dirs.Where(Directory.Exists).SelectMany(dir => Directory.EnumerateFiles(dir, "*.blk", SearchOption.AllDirectories)).OrderBy(path => new FileInfo(path).Length).ToArray();
        }
        var inputs = paths.Select(path => new FileInfo(Path.GetFullPath(path))).ToArray();
        File.WriteAllText("inputs.json", JsonSerializer.Serialize(inputs.Select(file => new { path = file.FullName, bytes = file.Length, modified_utc = file.LastWriteTimeUtc }), new JsonSerializerOptions { WriteIndented = true }));
        Directory.CreateDirectory("dxbc");
        var logger = new ProbeLogger();
        Logger.Default = logger;
        Logger.Flags = LoggerEvent.Error;
        var manager = new AssetsManager { Game = GameManager.GetGame(game), SkipProcess = true, ResolveDependencies = false };
        // Process each bundle before clearing its streams: avoids retaining a whole .blk in memory.
        manager.AfterBundleLoaded = () =>
        {
            foreach (var file in manager.assetsFileList)
            {
                foreach (var info in file.m_Objects)
                {
                    objects++;
                    if (Environment.GetEnvironmentVariable("HOYO_OBJECT_INDEX") == "1") Console.Error.WriteLine("OBJECT " + file.fileName + " " + info.m_PathID + " class=" + info.classID + " bytes=" + info.byteSize);
                    if (info.classID == 1328319099 && Environment.GetEnvironmentVariable("HOYO_DUMP_EXTERNAL") == "1") {
                        var externalReader=new ObjectReader(file.reader,file,info,manager.Game);externalReader.Reset();
                        Directory.CreateDirectory("external-programs");File.WriteAllBytes(Path.Combine("external-programs",info.m_PathID+".bin"),externalReader.ReadBytes(checked((int)info.byteSize)));
                    }
                    if (info.classID != 48 && info.classID != 72) continue;
                    if (info.classID == 48) shaders++; else compute++;
                    if (Environment.GetEnvironmentVariable("HOYO_DUMP_SHADER") == "1" && info.serializedType.m_Type?.m_Nodes?.Count > 0) {
                        Directory.CreateDirectory("type-trees");
                        File.WriteAllText(Path.Combine("type-trees",Convert.ToHexString(info.serializedType.m_OldTypeHash)+".json"),JsonSerializer.Serialize(info.serializedType.m_Type, new JsonSerializerOptions {IncludeFields=true}));
                    }
                    var reader = new ObjectReader(file.reader, file, info, manager.Game);
                    reader.Reset();
                    string source = file.originalPath + "|" + file.fileName + "|" + info.m_PathID + "|" + info.classID;
                    Console.Error.WriteLine("SHADER " + source + " bytes=" + info.byteSize + " type=" + Convert.ToHexString(info.serializedType.m_OldTypeHash) + " unity=" + string.Join(".",reader.version));
                    // Current GI 7.2 Shader payloads contain plain DXBC containers after bundle decompression.
                    // This is not a generic Unity compressed Shader exporter.
                    byte[] raw = reader.ReadBytes(checked((int)info.byteSize));
                    if (Environment.GetEnvironmentVariable("HOYO_DUMP_SHADER") == "1") { Directory.CreateDirectory("raw-input"); File.WriteAllBytes(Path.Combine("raw-input", info.m_PathID + "-" + raw.Length + ".bin"),raw); }
                    // SR dictionaries are not executable programs: require decoded segment provenance.
                    if (game != GameType.SR || info.classID != 48) Scan(raw, source);
                    int zstdFrames = game != GameType.GI ? ScanZstdFrames(raw, source) : 0;
                    if (game == GameType.HYG_CB1 && info.classID == 48 && zstdFrames > 0) continue;
                    if (game == GameType.SR && info.classID == 48) {
                        try {
                            if (!ScanSrSegments(raw, source)) {
                                if (ScanSrExternal(raw,source,id=>{
                                    var item=file.m_Objects.FirstOrDefault(x=>x.m_PathID==id);
                                    if(item==null || item.classID!=1328319099)throw new InvalidDataException("External Shader reference unresolved");
                                    var r=new ObjectReader(file.reader,file,item,manager.Game);r.Reset();return r.ReadBytes(checked((int)item.byteSize));
                                })) continue;
                                reader.Reset();
                                var empty = new Shader(reader);
                                if (empty.compressedBlob != null && empty.offsets != null) {
                                    for (int pi = 0; pi < empty.offsets.Length; pi++) for (int si = 0; si < empty.offsets[pi].Length; si++) {
                                        int off = checked((int)empty.offsets[pi][si]), packed = checked((int)empty.compressedLengths[pi][si]), size = checked((int)empty.decompressedLengths[pi][si]);
                                        byte[] bytes = new byte[size];
                                        if (LZ4_decompress_safe(empty.compressedBlob.AsSpan(off, packed).ToArray(), bytes, packed, size) != size) throw new InvalidDataException("SR embedded Unity code decode failed");
                                        Scan(bytes,source+"|embedded-unity="+pi+"/"+si);
                                    }
                                    Console.Error.WriteLine("SR_EMBEDDED_UNITY " + source); continue;
                                }
                                if (empty.platformInfos == null || empty.platformInfos.Any(p => p.m_SubProgramCodeOffsets.Length != 0 || p.m_CompressedCodeBlob.Length != 0))
                                    throw new InvalidDataException("SR segment table missing for non-empty Shader");
                                Console.Error.WriteLine("SR_EMPTY_SHADER " + source);
                            }
                        } catch (Exception e) { logger.Errors++; Console.Error.WriteLine("SR_SEGMENT_ERROR " + source + " " + e); }
                        continue;
                    }
                    if (game != GameType.GI && info.classID == 48) {
                        try {
                            reader.Reset();
                            var shader = new Shader(reader);
                            if (shader.compressedBlob != null && shader.offsets != null) {
                                for (int pi = 0; pi < shader.offsets.Length; pi++)
                                for (int si = 0; si < shader.offsets[pi].Length; si++) {
                                    int offset = checked((int)shader.offsets[pi][si]);
                                    int packed = checked((int)shader.compressedLengths[pi][si]);
                                    int size = checked((int)shader.decompressedLengths[pi][si]);
                                    if (size < 0 || size > 256 * 1024 * 1024) throw new InvalidDataException("Shader decompression exceeds quota");
                                    var bytes = new byte[size];
                                    if (Environment.GetEnvironmentVariable("HOYO_DUMP_SHADER") == "1") {
                                        Directory.CreateDirectory("raw-segments");
                                        File.WriteAllBytes(Path.Combine("raw-segments", info.m_PathID + "-" + pi + "-" + si + ".bin"), shader.compressedBlob.AsSpan(offset, packed).ToArray());
                                        Console.Error.WriteLine("SEGMENT " + pi + " " + si + " offset=" + offset + " packed=" + packed + " size=" + size + " blob=" + shader.compressedBlob.Length);
                                    }
                                    int wrote;
                                    var compressed = shader.compressedBlob.AsSpan(offset, packed);
                                    if (packed >= 4 && BinaryPrimitives.ReadUInt32LittleEndian(compressed) == 0xFD2FB528) {
                                        using var decoder = new ZstdSharp.Decompressor();
                                        wrote = decoder.Unwrap(compressed, bytes);
                                    } else wrote = AnimeStudio.LZ4.Instance.Decompress(compressed, bytes);
                                    if (wrote != size) throw new InvalidDataException("Shader decompression size mismatch");
                                    Scan(bytes, source + "|platform=" + pi + "|segment=" + si);
                                }
                            }
                        } catch (Exception e) {
                            logger.Errors++;
                            Console.Error.WriteLine("SHADER_PARSE_ERROR " + source + " " + e);
                            if (Environment.GetEnvironmentVariable("HOYO_DUMP_SHADER") == "1") {
                                reader.Reset(); Directory.CreateDirectory("raw-shader");
                                File.WriteAllBytes(Path.Combine("raw-shader", info.m_PathID + ".bin"), reader.ReadBytes(checked((int)info.byteSize)));
                            }
                        }
                    }
                }
            }
            manager.ClearLoadedAssets();
        };
        foreach (string path in paths)
        {
            Console.Error.WriteLine("FILE " + path);
            // Do NOT use MergeSplitAssets or dependency loading: they can write beside input resources.
            manager.LoadFiles(new[] { Path.GetFullPath(path) }, false);
            manager.Clear();
            Console.Error.WriteLine($"TOTAL objects={objects} shader={shaders} compute={compute} containers={containers} unique={Seen.Count} errors={logger.Errors}");
        }
        File.WriteAllText("summary.json", JsonSerializer.Serialize(new { scope = scanMode ? "base-and-persistent-blk" : "explicit-files", files = paths.Length, objects, shaders, compute, containers, unique_dxbc = Seen.Count, errors = logger.Errors }, new JsonSerializerOptions { WriteIndented = true }));
        return logger.Errors == 0 ? 0 : 1;
    }
}
