# =============================================================================
#  ProcWatch - Generateur d'icone
# -----------------------------------------------------------------------------
#  Genere src/assets/icon.ico (multi-resolutions, pour l'icone de l'executable)
#  et src/assets/icon.png (32x32, embarque dans le binaire pour la zone de
#  notification via go:embed).
#
#  Ce script n'a besoin d'etre relance que si le visuel de l'icone change :
#     powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
# =============================================================================

[CmdletBinding()]
param(
    [string] $OutputDir = ''
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

if ([string]::IsNullOrWhiteSpace($OutputDir)) {
    $root = $PSScriptRoot
    if ([string]::IsNullOrWhiteSpace($root)) { $root = Split-Path -Parent $MyInvocation.MyCommand.Path }
    if ([string]::IsNullOrWhiteSpace($root)) { $root = (Get-Location).Path }
    $OutputDir = Join-Path $root '..\src\assets'
}

$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)
if (-not (Test-Path $OutputDir)) { New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null }

# --- Palette ----------------------------------------------------------------
$colTop    = [System.Drawing.Color]::FromArgb(255, 41, 98, 175)   # bleu clair
$colBottom = [System.Drawing.Color]::FromArgb(255, 18, 42, 84)    # bleu nuit
$colGlass  = [System.Drawing.Color]::FromArgb(255, 255, 255, 255) # loupe
$colDot    = [System.Drawing.Color]::FromArgb(255, 64, 214, 122)  # temoin actif

function New-RoundedPath {
    param([single]$X, [single]$Y, [single]$W, [single]$H, [single]$R)
    $p = New-Object System.Drawing.Drawing2D.GraphicsPath
    $d = $R * 2
    $p.AddArc($X,           $Y,           $d, $d, 180, 90)
    $p.AddArc($X + $W - $d, $Y,           $d, $d, 270, 90)
    $p.AddArc($X + $W - $d, $Y + $H - $d, $d, $d,   0, 90)
    $p.AddArc($X,           $Y + $H - $d, $d, $d,  90, 90)
    $p.CloseFigure()
    return $p
}

function New-IconBitmap {
    param([int]$Size)

    $bmp = New-Object System.Drawing.Bitmap($Size, $Size, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g   = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode     = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.Clear([System.Drawing.Color]::Transparent)

    $s   = [single]$Size
    $pad = $s * 0.04

    # Fond : carre arrondi degrade
    $path = New-RoundedPath -X $pad -Y $pad -W ($s - 2 * $pad) -H ($s - 2 * $pad) -R ($s * 0.22)
    $rect = New-Object System.Drawing.RectangleF($pad, $pad, ($s - 2 * $pad), ($s - 2 * $pad))
    $brush = New-Object System.Drawing.Drawing2D.LinearGradientBrush($rect, $colTop, $colBottom, 90.0)
    $g.FillPath($brush, $path)
    $brush.Dispose(); $path.Dispose()

    # Loupe : anneau + manche
    $penW  = [Math]::Max(1.0, $s * 0.095)
    $pen   = New-Object System.Drawing.Pen($colGlass, $penW)
    $pen.StartCap = [System.Drawing.Drawing2D.LineCap]::Round
    $pen.EndCap   = [System.Drawing.Drawing2D.LineCap]::Round

    $cx = $s * 0.42; $cy = $s * 0.42; $r = $s * 0.20
    $g.DrawEllipse($pen, ($cx - $r), ($cy - $r), (2 * $r), (2 * $r))

    $k = 0.7071
    $g.DrawLine($pen, ($cx + $r * $k), ($cy + $r * $k), ($s * 0.76), ($s * 0.76))
    $pen.Dispose()

    # Temoin d'activite
    $dotR = $s * 0.105
    $dotB = New-Object System.Drawing.SolidBrush($colDot)
    $g.FillEllipse($dotB, ($cx - $dotR), ($cy - $dotR), (2 * $dotR), (2 * $dotR))
    $dotB.Dispose()

    $g.Dispose()
    return $bmp
}

function Get-DibBytes {
    param([System.Drawing.Bitmap]$Bitmap)

    $w = $Bitmap.Width; $h = $Bitmap.Height
    $ms = New-Object System.IO.MemoryStream
    $bw = New-Object System.IO.BinaryWriter($ms)

    $andRow  = [int]([Math]::Floor(($w + 31) / 32) * 4)
    $andSize = $andRow * $h
    $xorSize = $w * $h * 4

    # BITMAPINFOHEADER (hauteur doublee : image XOR + masque AND)
    $bw.Write([int]40)
    $bw.Write([int]$w)
    $bw.Write([int]($h * 2))
    $bw.Write([int16]1)
    $bw.Write([int16]32)
    $bw.Write([int]0)
    $bw.Write([int]($xorSize + $andSize))
    $bw.Write([int]0); $bw.Write([int]0); $bw.Write([int]0); $bw.Write([int]0)

    # Pixels BGRA, lignes de bas en haut
    for ($y = $h - 1; $y -ge 0; $y--) {
        for ($x = 0; $x -lt $w; $x++) {
            $c = $Bitmap.GetPixel($x, $y)
            $bw.Write([byte]$c.B); $bw.Write([byte]$c.G); $bw.Write([byte]$c.R); $bw.Write([byte]$c.A)
        }
    }

    # Masque AND entierement a zero (transparence portee par le canal alpha)
    $bw.Write((New-Object byte[] $andSize))
    $bw.Flush()
    $bytes = $ms.ToArray()
    $bw.Dispose(); $ms.Dispose()
    return ,$bytes
}

function Get-PngBytes {
    param([System.Drawing.Bitmap]$Bitmap)
    $ms = New-Object System.IO.MemoryStream
    $Bitmap.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
    $bytes = $ms.ToArray()
    $ms.Dispose()
    return ,$bytes
}

# --- Construction du fichier .ico -------------------------------------------
$sizes  = @(16, 24, 32, 48, 64, 256)
$images = @()

foreach ($size in $sizes) {
    $bmp = New-IconBitmap -Size $size
    # Les grandes tailles sont stockees en PNG (supporte depuis Windows Vista),
    # les petites en DIB non compresse pour une compatibilite maximale.
    if ($size -ge 256) { $data = Get-PngBytes -Bitmap $bmp } else { $data = Get-DibBytes -Bitmap $bmp }
    $images += [pscustomobject]@{ Size = $size; Data = $data }

    if ($size -eq 32) {
        $pngPath = Join-Path $OutputDir 'icon.png'
        $bmp.Save($pngPath, [System.Drawing.Imaging.ImageFormat]::Png)
        Write-Host ("  [OK] {0}  ({1} octets)" -f $pngPath, (Get-Item $pngPath).Length)
    }
    $bmp.Dispose()
}

$icoPath = Join-Path $OutputDir 'icon.ico'
$fs = [System.IO.File]::Create($icoPath)
$bw = New-Object System.IO.BinaryWriter($fs)

# ICONDIR
$bw.Write([int16]0)                 # reserve
$bw.Write([int16]1)                 # type = icone
$bw.Write([int16]$images.Count)     # nombre d'images

# ICONDIRENTRY (16 octets par image)
$offset = 6 + (16 * $images.Count)
foreach ($img in $images) {
    $dim = if ($img.Size -ge 256) { 0 } else { $img.Size }
    $bw.Write([byte]$dim)           # largeur (0 => 256)
    $bw.Write([byte]$dim)           # hauteur
    $bw.Write([byte]0)              # palette
    $bw.Write([byte]0)              # reserve
    $bw.Write([int16]1)             # plans
    $bw.Write([int16]32)            # bits par pixel
    $bw.Write([int]$img.Data.Length)
    $bw.Write([int]$offset)
    $offset += $img.Data.Length
}
foreach ($img in $images) { $bw.Write($img.Data) }

$bw.Flush(); $bw.Dispose(); $fs.Dispose()
Write-Host ("  [OK] {0}  ({1} octets, {2} resolutions)" -f $icoPath, (Get-Item $icoPath).Length, $images.Count)
Write-Host ''
Write-Host 'Icones generees.'
