// Offline layout research. Run in a dedicated output directory; never in the game directory.
using AnimeStudio;
using System.Text.Json;
using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Text;

class StageLogger : ILogger
{
    public int Errors;
    public void Log(LoggerEvent kind, string message)
    {
        if (kind != LoggerEvent.Error) return;
        Errors++;
        Console.Error.WriteLine(message);
    }
}
class Stages
{
    static readonly Dictionary<string, int> Inventory = new();
    static void InventoryDxbc(byte[] data)
    {
        for (int p = 0; p + 32 <= data.Length; p++)
        {
            if (!data.AsSpan(p, 4).SequenceEqual("DXBC"u8)) continue;
            uint size = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + 24));
            uint count = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p + 28));
            if (size < 32 || size > data.Length-p || count > (size-32)/4) continue;
            bool valid = true; int stage = -1;
            for (int i = 0; i < count; i++)
            {
                uint off = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p+32+4*i));
                if (off < 32+4*count || off > size-8) { valid = false; break; }
                uint length = BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p+(int)off+4));
                if (length > size-off-8) { valid = false; break; }
                string tag = Encoding.ASCII.GetString(data, p+(int)off, 4);
                if ((tag == "SHDR" || tag == "SHEX") && length >= 8)
                    stage = (int)(BinaryPrimitives.ReadUInt32LittleEndian(data.AsSpan(p+(int)off+8)) >> 16);
                if (tag == "DXIL") {
                    int start = p + (int)off + 8;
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
            string hash = Convert.ToHexStringLower(SHA256.HashData(data.AsSpan(p,(int)size)));
            Inventory[hash] = stage;
            p += (int)size-1;
        }
    }
    static object Describe(SerializedProgram program) => program?.m_SubPrograms?.Select(s => new {
        blob = s.m_BlobIndex, global = s.m_GlobalKeywordIndices ?? s.m_KeywordIndices,
        local = s.m_LocalKeywordIndices, tier = s.m_ShaderHardwareTier,
        kind = s.m_GpuProgramType.ToString(), dependent = s.m_ResearchDependentBlobIndex,
        bindings = new {channels=s.m_Channels, parameters=s.m_Parameters, vectors=s.m_VectorParams, matrices=s.m_MatrixParams,
            textures=s.m_TextureParams, buffers=s.m_BufferParams, constants=s.m_ConstantBuffers,
            constantBindings=s.m_ConstantBufferBindings, uavs=s.m_UAVParams, samplers=s.m_Samplers},
        trailer = s.m_ResearchTrailer == null ? null : Convert.ToHexString(s.m_ResearchTrailer)
    });
    static object Players(SerializedProgram program) => program?.m_PlayerSubPrograms?.Select(group => group.Select(s => new {blob=s.m_BlobIndex, keywords=s.m_KeywordIndices, requirements=s.m_ShaderRequirements, kind=s.m_GpuProgramType.ToString()}));
    static object ReadGiExtensionTail(ObjectReader reader)
    {
        var references = Enumerable.Range(0, reader.ReadInt32()).Select(_ => new {file=reader.ReadInt32(), path=reader.ReadInt64()}).ToArray();
        uint flag = reader.ReadUInt32();
        if (reader.BytesLeft() == 0) return new {references, flag};
        var names = Enumerable.Range(0, reader.ReadInt32()).Select(_ => Enumerable.Range(0, reader.ReadInt32()).Select(_ => new {name=reader.ReadAlignedString(), index=reader.ReadUInt32()}).ToArray()).ToArray();
        var groups = Enumerable.Range(0, reader.ReadInt32()).Select(_ => Enumerable.Range(0, reader.ReadInt32()).Select(_ => reader.ReadAlignedString()).ToArray()).ToArray();
        var records16 = Enumerable.Range(0, reader.ReadInt32()).Select(_ => Enumerable.Range(0, 4).Select(_ => reader.ReadUInt32()).ToArray()).ToArray();
        var records20 = Enumerable.Range(0, reader.ReadInt32()).Select(_ => Enumerable.Range(0, 5).Select(_ => reader.ReadUInt32()).ToArray()).ToArray();
        uint? final = reader.BytesLeft() == 4 ? reader.ReadUInt32() : null;
        return new {references, flag, names, groups, records16, records20, final};
    }
    static Shader ReadShader(ObjectReader reader) {
        if (!reader.Game.Type.IsSR()) return new Shader(reader);
        // Current SR installs contain two already observed serialized layouts.
        // Parse each complete object, never merge bytes from different attempts.
        int errorsBefore = ((StageLogger)Logger.Default).Errors;
        foreach (bool modern in new[] {true, false}) {
            Environment.SetEnvironmentVariable("HOYO_SR_TEXTURE_NO_SPACE", "1");
            Environment.SetEnvironmentVariable("HOYO_SR_PASS_MASK", modern ? "1" : null);
            Environment.SetEnvironmentVariable("HOYO_SR_PLATFORM_PREFIX8", modern ? "1" : null);
            reader.Reset();
            try {
                var result = new Shader(reader);
                if (reader.BytesLeft() != 0) throw new InvalidDataException("SR layout has unread data");
                ((StageLogger)Logger.Default).Errors = errorsBefore;
                return result;
            } catch (Exception error) when (modern && (error is InvalidDataException || error is EndOfStreamException)) { }
        }
        throw new InvalidDataException("Unsupported SR layout");
    }
    static int Main(string[] paths)
    {
        if (paths.Length == 0) return 2;
        GameType game = GameType.GI;
        if (paths[0] == "--game") {
            if (paths.Length < 3 || !Enum.TryParse<GameType>(paths[1], out game)) return 2;
            paths=paths.Skip(2).ToArray();
        }
        if (paths[0] == "--inputs")
        {
            if (paths.Length != 2) return 2;
            paths=File.ReadAllLines(paths[1]).Where(p=>!string.IsNullOrWhiteSpace(p)).Select(Path.GetFullPath).Distinct().ToArray();
            if (paths.Length==0 || paths.Length>20000) return 2;
        }
        if (paths[0] == "--scan")
        {
            if (paths.Length != 2) return 2;
            string root = Path.GetFullPath(paths[1]);
            paths = new[] { Path.Combine(root,"StreamingAssets/AssetBundles/blocks"), Path.Combine(root,"Persistent/AssetBundles/blocks") }
                .Where(Directory.Exists).SelectMany(d => Directory.EnumerateFiles(d,"*.blk",SearchOption.AllDirectories))
                .OrderBy(p => new FileInfo(p).Length).ToArray();
        }
        var only = Environment.GetEnvironmentVariable("HOYO_STAGE_ID");
        var idList = Environment.GetEnvironmentVariable("HOYO_STAGE_IDS_FILE");
        HashSet<long> selectedIds = null;
        if (!string.IsNullOrEmpty(idList)) {
            if (!string.IsNullOrEmpty(only)) return 2;
            var lines = File.ReadAllLines(idList);
            if (lines.Length == 0 || lines.Length > 4096) return 2;
            selectedIds = new HashSet<long>();
            foreach (var line in lines) {
                if (!long.TryParse(line, out var id) || !selectedIds.Add(id)) return 2;
            }
        }
        var ownerList = Environment.GetEnvironmentVariable("HOYO_STAGE_OWNERS_FILE");
        HashSet<string> selectedOwners = null;
        var seenOwners = new HashSet<string>(StringComparer.Ordinal);
        if (!string.IsNullOrEmpty(ownerList)) {
            if (selectedIds != null || !string.IsNullOrEmpty(only)) return 2;
            var ownerLines = File.ReadAllLines(ownerList);
            if (ownerLines.Length == 0 || ownerLines.Length > 4096) return 2;
            selectedOwners = new HashSet<string>(StringComparer.Ordinal);
            foreach (var line in ownerLines) {
                var parts = line.Split('|');
                if (parts.Length != 3 || !Path.IsPathFullyQualified(parts[0]) || Path.GetFullPath(parts[0]) != parts[0] || string.IsNullOrEmpty(parts[1]) || !long.TryParse(parts[2], out var ownerId) || ownerId.ToString() != parts[2] || !selectedOwners.Add(line)) return 2;
            }
        }
        var seenSelectedIds = new HashSet<long>();
        Directory.CreateDirectory("objects");
        var logger = new StageLogger();
        Logger.Default = logger;
        Logger.Flags = LoggerEvent.Error;
        int parsed = 0, failed = 0, files = 0, compute = 0;
        string inputPath = "";
        var manager = new AssetsManager { Game = GameManager.GetGame(game), SkipProcess = true, ResolveDependencies = false };
        manager.AfterBundleLoaded = () => {
            foreach (var file in manager.assetsFileList)
            foreach (var info in file.m_Objects)
            {
                if (info.classID == 1328319099) {
                    var external = new ObjectReader(file.reader, file, info, manager.Game);
                    external.Reset();
                    if (info.byteSize > 256 * 1024 * 1024) throw new InvalidDataException("External program exceeds quota");
                    Directory.CreateDirectory("external-programs");
                    string identity = inputPath + "|" + file.fileName;
                    string owner = Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(identity)));
                    string externalDir = Path.Combine("external-programs", owner);
                    Directory.CreateDirectory(externalDir);
                    File.WriteAllBytes(Path.Combine(externalDir, info.m_PathID + ".bin"), external.ReadBytes(checked((int)info.byteSize)));
                }
                if (info.classID != 48 && info.classID != 72) continue;
                if (Environment.GetEnvironmentVariable("HOYO_COMPUTE_ONLY")=="1" && info.classID!=72) continue;
                if (selectedOwners != null) {
                    var ownerKey = inputPath + "|" + file.fileName + "|" + info.m_PathID;
                    if (!selectedOwners.Contains(ownerKey)) continue;
                    if (!seenOwners.Add(ownerKey)) { failed++; Console.Error.WriteLine("FAIL duplicate owner: " + ownerKey); continue; }
                }
                if (!string.IsNullOrEmpty(only) && info.m_PathID.ToString()!=only) continue;
                if (selectedIds != null && !selectedIds.Contains(info.m_PathID)) continue;
                if (selectedIds != null) seenSelectedIds.Add(info.m_PathID);
                if (Environment.GetEnvironmentVariable("HOYO_STAGE_TYPES_ONLY") == "1") {
                    Console.WriteLine(JsonSerializer.Serialize(new { inventoryOnly=true, source=inputPath, cab=file.fileName, id=info.m_PathID, type=Convert.ToHexString(info.serializedType.m_OldTypeHash), bytes=info.byteSize }));
                    continue;
                }
                var reader = new ObjectReader(file.reader, file, info, manager.Game);
                reader.Reset();
                // Stage-table-only research can avoid a redundant full raw-object copy.
                // Coverage then comes from referenced programs, never this raw inventory.
                byte[] rawObject = Array.Empty<byte>();
                if (info.classID == 72 || Environment.GetEnvironmentVariable("HOYO_SKIP_RAW_INVENTORY") != "1") {
                    rawObject = reader.ReadBytes(checked((int)info.byteSize));
                    InventoryDxbc(rawObject);
                }
                if (info.classID == 48 && Environment.GetEnvironmentVariable("HOYO_EXPORT_SHADER_RAW")=="1") {
                    string rawIdentity=inputPath+"|"+file.fileName+"|"+info.m_PathID;
                    string rawPrefix=Path.Combine("objects",Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(rawIdentity))));
                    File.WriteAllBytes(rawPrefix+".shader.raw",rawObject);
                    File.WriteAllText(rawPrefix+".shader.json",JsonSerializer.Serialize(new {source=inputPath,cab=file.fileName,id=info.m_PathID,bytes=info.byteSize}));
                }
                if (info.classID == 72) {
                    compute++;
                    if(Environment.GetEnvironmentVariable("HOYO_EXPORT_COMPUTE_RAW")=="1") {
                        string identity=inputPath+"|"+file.fileName+"|"+info.m_PathID;
                        string prefix=Path.Combine("objects",Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(identity))));
                        File.WriteAllBytes(prefix+".compute.raw",rawObject);
                        File.WriteAllText(prefix+".compute.json",JsonSerializer.Serialize(new {source=inputPath,cab=file.fileName,id=info.m_PathID,bytes=info.byteSize,type=Convert.ToHexString(info.serializedType.m_OldTypeHash),parsed=false,typeTree=info.serializedType.m_Type?.m_Nodes},new JsonSerializerOptions {IncludeFields=true}));
                    }
                    continue;
                }
                try
                {
                    var shader = ReadShader(reader);
                    if (shader.m_ParsedForm == null) throw new InvalidDataException("No parsed shader metadata");
                    // Preserve the unexplained tail count. Parsing a stage table is NOT complete object validation.
                    object giExtensionTail = null;
                    if (game == GameType.GI && Environment.GetEnvironmentVariable("HOYO_GI_EXTENSION_TAIL") == "1") giExtensionTail = ReadGiExtensionTail(reader);
                    int remaining = reader.BytesLeft();
                    string identity = inputPath + "|" + file.fileName + "|" + info.m_PathID;
                    string prefix = Path.Combine("objects", Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(identity))));
                    File.WriteAllBytes(prefix + ".blob", shader.compressedBlob ?? Array.Empty<byte>());
                    var metadata = new {
                        id = info.m_PathID, name = shader.Name, source = inputPath, cab = file.fileName, type = Convert.ToHexString(info.serializedType.m_OldTypeHash),
                        bytes = info.byteSize, remaining, giExtensionTail, keywordNames=shader.m_ParsedForm.m_KeywordNames, keywordFlags=shader.m_ParsedForm.m_KeywordFlags,
                        platforms = shader.platforms.Select(p => p.ToString()),
                        offsets = shader.offsets, compressed = shader.compressedLengths,
                        decompressed = shader.decompressedLengths, blobBytes = shader.compressedBlob?.Length ?? 0, platformInfos = shader.platformInfos,
                        researchHygDictionaries = shader.researchHygDictionaries, researchHygOpaqueTail = shader.researchHygOpaqueTail,
                        passes = shader.m_ParsedForm.m_SubShaders.SelectMany((s, si) => s.m_Passes.Select((p, pi) => new {
                            si, pi, state = p.m_State, passType = p.m_Type.ToString(), passName = p.m_Name, nameIndices = p.m_NameIndices, passLocalKeywordMask = p.m_LocalKeywordMask, passGlobalKeywordMask = p.m_GlobalKeywordMask, passKeywordStateMask = p.m_SerializedKeywordStateMask, programMask = p.m_ProgramMask, vs = Describe(p.progVertex), hs = Describe(p.progHull),
                            ds = Describe(p.progDomain), gs = Describe(p.progGeometry), ps = Describe(p.progFragment),
                            extra = p.m_ResearchExtraPrograms?.Select(Describe),
                            parameterBlobIndices = new {vs=p.progVertex?.m_ParameterBlobIndices,ps=p.progFragment?.m_ParameterBlobIndices,gs=p.progGeometry?.m_ParameterBlobIndices,hs=p.progHull?.m_ParameterBlobIndices,ds=p.progDomain?.m_ParameterBlobIndices},
                            stageKeywordMasks = new {vs=p.progVertex?.m_SerializedKeywordStateMask,ps=p.progFragment?.m_SerializedKeywordStateMask,gs=p.progGeometry?.m_SerializedKeywordStateMask,hs=p.progHull?.m_SerializedKeywordStateMask,ds=p.progDomain?.m_SerializedKeywordStateMask},
                            player = new {vs=Players(p.progVertex),ps=Players(p.progFragment),gs=Players(p.progGeometry),hs=Players(p.progHull),ds=Players(p.progDomain)}
                        }))
                    };
                    using (var output = File.Create(prefix + ".parsed.json")) JsonSerializer.Serialize(output, metadata, new JsonSerializerOptions {IncludeFields=true});
                    Console.WriteLine(JsonSerializer.Serialize(new { id = info.m_PathID, name = shader.Name, bytes = info.byteSize, remaining }));
                    if (remaining == 0) parsed++;
                    else { failed++; Console.Error.WriteLine($"FAIL {info.m_PathID}: unconsumed object bytes {remaining}"); }
                }
                catch (Exception e)
                {
                    failed++;
                    Console.Error.WriteLine(JsonSerializer.Serialize(new {failedObject=info.m_PathID, source=inputPath, cab=file.fileName, type=Convert.ToHexString(info.serializedType.m_OldTypeHash), bytes=info.byteSize, version=reader.version}));
                    Console.Error.WriteLine($"FAIL {info.m_PathID}: {e}");
                }
            }
            manager.ClearLoadedAssets();
        };
        foreach (string path in paths)
        {
            inputPath = Path.GetFullPath(path);
            Console.Error.WriteLine($"FILE {files+1}/{paths.Length} {inputPath}");
            manager.LoadFiles(new[] { inputPath }, false);
            // Loose SerializedFiles do not trigger the bundle callback. Bundle
            // callbacks already clear their assets, so only process pending loose files.
            if (manager.assetsFileList.Count > 0) manager.AfterBundleLoaded?.Invoke();
            manager.Clear();
            files++;
            Console.Error.WriteLine($"PROGRESS files={files} parsed={parsed} failed={failed} unique={Inventory.Count} errors={logger.Errors}");
        }
        var missingSelectedIds = selectedIds == null ? Array.Empty<long>() : selectedIds.Except(seenSelectedIds).OrderBy(x=>x).ToArray();
        var missingOwners = selectedOwners == null ? Array.Empty<string>() : selectedOwners.Except(seenOwners).OrderBy(x=>x).ToArray();
        File.WriteAllText("inventory.json", JsonSerializer.Serialize(Inventory));
        File.WriteAllText("stages-summary.json", JsonSerializer.Serialize(new { files, parsed, failed, compute, unique = Inventory.Count, errors = logger.Errors, missingSelectedIds, missingOwners }));
        return failed == 0 && logger.Errors == 0 && missingSelectedIds.Length == 0 && missingOwners.Length == 0 ? 0 : 1;
    }
}
