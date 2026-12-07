# =============================================================================
#  ProcWatch - Generateur d'icones
# -----------------------------------------------------------------------------
#  Genere dans src/assets :
#    icon.ico       icone de l'executable (multi-resolutions)
#    icon.png       32x32, embarque pour la zone de notification (go:embed)
#    type_md.ico    icones des types de fichiers ouverts par les visionneuses :
#    type_json.ico  page a coin plie et badge de couleur au pictogramme du
#    type_txt.ico   type. Compilees dans l'executable apres icon.ico, dans
#    type_nfo.ico   cet ordre (voir _compilation.bat et assets.go).
#
#  -Apercu <dossier> enregistre en plus une planche PNG de toutes les tailles.
#
#  Ce script n'a besoin d'etre relance que si un visuel change :
#     powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
#     _compilation.bat /res
# =============================================================================

[CmdletBinding()]
param(
    [string] $OutputDir = '',
    [string] $Apercu = ''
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

# Ecrit un fichier .ico a partir d'images { Size, Data }.
function Write-IcoFile {
    param([string]$Path, [object[]]$Images)
    $fs = [System.IO.File]::Create($Path)
    $bw = New-Object System.IO.BinaryWriter($fs)

    # ICONDIR
    $bw.Write([int16]0)                 # reserve
    $bw.Write([int16]1)                 # type = icone
    $bw.Write([int16]$Images.Count)     # nombre d'images

    # ICONDIRENTRY (16 octets par image)
    $offset = 6 + (16 * $Images.Count)
    foreach ($img in $Images) {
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
    foreach ($img in $Images) { $bw.Write($img.Data) }
    $bw.Flush(); $bw.Dispose(); $fs.Dispose()
    Write-Host ("  [OK] {0}  ({1} octets, {2} resolutions)" -f $Path, (Get-Item $Path).Length, $Images.Count)
}

# Les grandes tailles sont stockees en PNG (supporte depuis Windows Vista),
# les petites en DIB non compresse pour une compatibilite maximale.
function Get-IconImage {
    param([System.Drawing.Bitmap]$Bitmap, [int]$Size)
    if ($Size -ge 256) { $data = Get-PngBytes -Bitmap $Bitmap } else { $data = Get-DibBytes -Bitmap $Bitmap }
    return [pscustomobject]@{ Size = $Size; Data = $data }
}

# --- Icone de l'application --------------------------------------------------
$sizes  = @(16, 24, 32, 48, 64, 256)
$images = @()
foreach ($size in $sizes) {
    $bmp = New-IconBitmap -Size $size
    $images += Get-IconImage -Bitmap $bmp -Size $size
    if ($size -eq 32) {
        $pngPath = Join-Path $OutputDir 'icon.png'
        $bmp.Save($pngPath, [System.Drawing.Imaging.ImageFormat]::Png)
        Write-Host ("  [OK] {0}  ({1} octets)" -f $pngPath, (Get-Item $pngPath).Length)
    }
    $bmp.Dispose()
}
Write-IcoFile -Path (Join-Path $OutputDir 'icon.ico') -Images $images

# --- Icones des types de fichiers --------------------------------------------
# Page a coin plie (sombre pour le NFO) et badge de couleur portant le
# pictogramme du type, a la maniere des icones de documents de Windows 11.
# Chaque taille est dessinee pour elle-meme, coordonnees calees sur les
# pixels : une reduction de la grande image serait floue en 16x16.

function Get-Color {
    param([string]$Hex, [int]$Alpha = 255)
    $c = [System.Drawing.ColorTranslator]::FromHtml($Hex)
    return [System.Drawing.Color]::FromArgb($Alpha, $c.R, $c.G, $c.B)
}

$types = @(
    [pscustomobject]@{ Id = 'md';   Haut = '#6366F1'; Bas = '#3730A3'; Glyphe = '#FFFFFF'; Sombre = $false },
    [pscustomobject]@{ Id = 'json'; Haut = '#FCD34D'; Bas = '#F59E0B'; Glyphe = '#4A3000'; Sombre = $false },
    [pscustomobject]@{ Id = 'txt';  Haut = '#2DD4BF'; Bas = '#0F766E'; Glyphe = '#FFFFFF'; Sombre = $false },
    [pscustomobject]@{ Id = 'nfo';  Haut = '#E879F9'; Bas = '#9D174D'; Glyphe = '#FFFFFF'; Sombre = $true }
)
$typeSizes = @(16, 20, 24, 32, 40, 48, 64, 256)

function New-RoundPen {
    param([System.Drawing.Color]$Color, [single]$Width)
    $p = New-Object System.Drawing.Pen($Color, $Width)
    $p.StartCap = [System.Drawing.Drawing2D.LineCap]::Round
    $p.EndCap   = [System.Drawing.Drawing2D.LineCap]::Round
    $p.LineJoin = [System.Drawing.Drawing2D.LineJoin]::Round
    return $p
}

# Contour de la page : coin superieur droit coupe pour le pli.
function New-PagePath {
    param([single]$X0, [single]$Y0, [single]$X1, [single]$Y1, [single]$R, [single]$F)
    $p = New-Object System.Drawing.Drawing2D.GraphicsPath
    $p.AddLine(($X0 + $R), $Y0, ($X1 - $F), $Y0)
    $p.AddLine(($X1 - $F), $Y0, $X1, ($Y0 + $F))
    $p.AddLine($X1, ($Y0 + $F), $X1, ($Y1 - $R))
    $p.AddArc(($X1 - 2 * $R), ($Y1 - 2 * $R), (2 * $R), (2 * $R), 0, 90)
    $p.AddLine(($X1 - $R), $Y1, ($X0 + $R), $Y1)
    $p.AddArc($X0, ($Y1 - 2 * $R), (2 * $R), (2 * $R), 90, 90)
    $p.AddLine($X0, ($Y1 - $R), $X0, ($Y0 + $R))
    $p.AddArc($X0, $Y0, (2 * $R), (2 * $R), 180, 90)
    $p.CloseFigure()
    return $p
}

# Pictogramme du type, dans la boite (x, y, w, h) du badge.
function Draw-Glyph {
    param($G, $Type, [single]$X, [single]$Y, [single]$W, [single]$H, [int]$Size)
    $col = Get-Color $Type.Glyphe
    switch ($Type.Id) {
        'md' {
            # Logo Markdown : M et fleche vers le bas.
            $sw = [Math]::Max(1.3, $H * 0.2)
            $pen = New-RoundPen $col $sw
            $mw = $W * 0.56; $ins = $sw / 2
            $pts = @(
                (New-Object System.Drawing.PointF(($X + $ins), ($Y + $H - $ins))),
                (New-Object System.Drawing.PointF(($X + $ins), ($Y + $ins))),
                (New-Object System.Drawing.PointF(($X + $mw / 2), ($Y + $H * 0.52))),
                (New-Object System.Drawing.PointF(($X + $mw - $ins), ($Y + $ins))),
                (New-Object System.Drawing.PointF(($X + $mw - $ins), ($Y + $H - $ins)))
            )
            $G.DrawLines($pen, [System.Drawing.PointF[]]$pts)
            $ax = $X + $W * 0.82
            $G.DrawLine($pen, $ax, ($Y + $ins), $ax, ($Y + $H * 0.55))
            $pen.Dispose()
            $hw = [Math]::Max(1.6, $W * 0.17)
            $tri = @(
                (New-Object System.Drawing.PointF(($ax - $hw), ($Y + $H * 0.46))),
                (New-Object System.Drawing.PointF(($ax + $hw), ($Y + $H * 0.46))),
                (New-Object System.Drawing.PointF($ax, ($Y + $H)))
            )
            $b = New-Object System.Drawing.SolidBrush($col)
            $G.FillPolygon($b, [System.Drawing.PointF[]]$tri)
            $b.Dispose()
        }
        'json' {
            # Accolades { }.
            $sw = [Math]::Max(1.2, $H * 0.15)
            $pen = New-RoundPen $col $sw
            $bw = $W * 0.24; $t = $Y + $sw / 2; $bt = $Y + $H - $sw / 2; $m = $Y + $H / 2
            foreach ($cote in @(-1, 1)) {
                if ($cote -lt 0) { $ext = $X + $W * 0.06 + $bw; $int = $ext - $bw * 0.5; $pt = $ext - $bw }
                else { $ext = $X + $W * 0.94 - $bw; $int = $ext + $bw * 0.5; $pt = $ext + $bw }
                $pts = @(
                    (New-Object System.Drawing.PointF($ext, $t)),
                    (New-Object System.Drawing.PointF($int, ($t + $H * 0.12))),
                    (New-Object System.Drawing.PointF($int, ($m - $H * 0.1))),
                    (New-Object System.Drawing.PointF($pt, $m)),
                    (New-Object System.Drawing.PointF($int, ($m + $H * 0.1))),
                    (New-Object System.Drawing.PointF($int, ($bt - $H * 0.12))),
                    (New-Object System.Drawing.PointF($ext, $bt))
                )
                $G.DrawLines($pen, [System.Drawing.PointF[]]$pts)
            }
            if ($Size -ge 32) {
                # Deux-points au centre, comme une paire cle : valeur.
                $r = $sw * 0.55
                $b = New-Object System.Drawing.SolidBrush($col)
                $cx = $X + $W / 2
                $G.FillEllipse($b, ($cx - $r), ($m - $H * 0.22 - $r), (2 * $r), (2 * $r))
                $G.FillEllipse($b, ($cx - $r), ($m + $H * 0.22 - $r), (2 * $r), (2 * $r))
                $b.Dispose()
            }
            $pen.Dispose()
        }
        'txt' {
            # Lignes de texte de longueurs inegales.
            $sw = [Math]::Max(1.2, $H * 0.17)
            $pen = New-RoundPen $col $sw
            $x0 = $X + $sw / 2
            $rows = @(@(0.0, 1.0), @(0.5, 0.72), @(1.0, 0.88))
            foreach ($r in $rows) {
                $y = $Y + $sw / 2 + ($H - $sw) * $r[0]
                $G.DrawLine($pen, $x0, $y, ($x0 + ($W - $sw) * $r[1]), $y)
            }
            $pen.Dispose()
        }
        'nfo' {
            # Blocs de l'ANSI art : plein, moyen, clair (comme ▓▒░).
            $n = 3; $gap = [Math]::Max(1.0, $W * 0.08)
            $bw = ($W - $gap * ($n - 1)) / $n
            $rows = 2; $bh = ($H - $gap) / $rows
            for ($r = 0; $r -lt $rows; $r++) {
                for ($c = 0; $c -lt $n; $c++) {
                    $k = [Math]::Min($n - 1, $c + $r)
                    $alpha = @(255, 165, 85)[$k]
                    $b = New-Object System.Drawing.SolidBrush((Get-Color $Type.Glyphe $alpha))
                    $G.FillRectangle($b, ($X + $c * ($bw + $gap)), ($Y + $r * ($bh + $gap)), $bw, $bh)
                    $b.Dispose()
                }
            }
        }
    }
}

# Contenu de la page, au-dessus du badge (a partir de 24 pixels).
function Draw-PageContent {
    param($G, $Type, [single]$X0, [single]$Y0, [single]$X1, [single]$Fold, [single]$S, [single]$Limit)
    $sw = [Math]::Max(1.0, $S * 0.045)
    $left = $X0 + $S * 0.1
    $right = $X1 - $S * 0.1
    $ys = @(($Y0 + $S * 0.17), ($Y0 + $S * 0.27), ($Y0 + $S * 0.37))
    if ($Type.Sombre) {
        # NFO : rangees de blocs neon, de plus en plus clairsemes vers la droite.
        $cols = @('#22D3EE', '#A78BFA', '#F472B6')
        $b = [Math]::Max(1.0, $S * 0.065); $step = $b + [Math]::Max(1.0, $S * 0.02)
        for ($r = 0; $r -lt 3; $r++) {
            $y = $ys[$r] - $b / 2
            if ($y + $b -gt $Limit) { continue }
            $end = $right; if ($r -eq 0) { $end = $X1 - $Fold - $S * 0.04 }
            $i = 0
            for ($x = $left; $x + $b -le $end; $x += $step) {
                $alpha = [Math]::Max(40, 255 - ($i + $r) * 45)
                $br = New-Object System.Drawing.SolidBrush((Get-Color $cols[$r] ([int]$alpha)))
                $G.FillRectangle($br, $x, $y, $b, $b)
                $br.Dispose(); $i++
            }
        }
        return
    }
    $grey = Get-Color '#C5CEDB'
    for ($r = 0; $r -lt 3; $r++) {
        $y = $ys[$r]
        if ($y + $sw -gt $Limit) { continue }
        $x = $left; $end = $right; $w = $sw; $col = $grey
        if ($r -eq 0) { $end = $X1 - $Fold - $S * 0.04 }
        switch ($Type.Id) {
            'md'   { if ($r -eq 0) { $w = $sw * 1.6; $col = Get-Color $Type.Bas 200; $end = $left + ($end - $left) * 0.7 } }
            'json' { $x = $left + $r * $S * 0.07; if ($r -eq 2) { $end = $right - $S * 0.12 } }
        }
        $pen = New-RoundPen $col $w
        $G.DrawLine($pen, $x, $y, $end, $y)
        $pen.Dispose()
    }
}

function New-TypeBitmap {
    param($Type, [int]$Size)
    $bmp = New-Object System.Drawing.Bitmap($Size, $Size, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::Half
    $g.Clear([System.Drawing.Color]::Transparent)
    $s = [single]$Size
    $small = $Size -le 20

    # Page, calee sur les pixels ; trait de 1 pixel jusqu'a 48.
    $x0 = [Math]::Round($s * 0.18); $x1 = [Math]::Round($s * 0.86)
    $y0 = [Math]::Round($s * 0.05); $y1 = [Math]::Round($s * 0.95)
    if ($small) { $x0 = [Math]::Round($s * 0.22); $x1 = $Size - 1; $y0 = 0; $y1 = $Size - 1 }
    $stroke = [Math]::Max(1.0, [Math]::Round($s / 48.0))
    $half = $stroke / 2
    $r = [Math]::Max(1.0, $s * 0.07); $f = [Math]::Round($s * 0.26)
    $page = New-PagePath ($x0 + $half) ($y0 + $half) ($x1 - $half) ($y1 - $half) $r $f
    $prect = New-Object System.Drawing.RectangleF($x0, $y0, ($x1 - $x0), ($y1 - $y0))
    if ($Type.Sombre) { $pTop = Get-Color '#2B2F4A'; $pBot = Get-Color '#14162A'; $pLine = Get-Color '#0A0B16'; $pFold = Get-Color '#4A5078' }
    else { $pTop = Get-Color '#FFFFFF'; $pBot = Get-Color '#EEF2F8'; $pLine = Get-Color '#A7B2C3'; $pFold = Get-Color '#D3DAE5' }
    $pb = New-Object System.Drawing.Drawing2D.LinearGradientBrush($prect, $pTop, $pBot, 90.0)
    $g.FillPath($pb, $page); $pb.Dispose()
    $pen = New-Object System.Drawing.Pen($pLine, $stroke)
    $pen.LineJoin = [System.Drawing.Drawing2D.LineJoin]::Round
    $g.DrawPath($pen, $page)

    # Pli du coin.
    $fx = $x1 - $half - $f; $fy = $y0 + $half + $f
    $fold = New-Object System.Drawing.Drawing2D.GraphicsPath
    $fold.AddLine($fx, ($y0 + $half), $fx, ($fy - $r * 0.6))
    $fold.AddArc($fx, ($fy - 2 * $r * 0.6), (2 * $r * 0.6), (2 * $r * 0.6), 180, -90)
    $fold.AddLine(($fx + $r * 0.6), $fy, ($x1 - $half), $fy)
    $fold.CloseFigure()
    $fb = New-Object System.Drawing.SolidBrush($pFold)
    $g.FillPath($fb, $fold); $fb.Dispose()
    $g.DrawPath($pen, $fold)
    $pen.Dispose(); $fold.Dispose(); $page.Dispose()

    # Badge : debordant a gauche de la page, en bas.
    if ($small) { $bx0 = 0; $bx1 = [Math]::Round($s * 0.78); $by0 = [Math]::Round($s * 0.42); $by1 = $Size - 1 }
    else { $bx0 = [Math]::Round($s * 0.05); $bx1 = [Math]::Round($s * 0.72); $by0 = [Math]::Round($s * 0.5); $by1 = [Math]::Round($s * 0.87) }

    if (-not $small) { Draw-PageContent $g $Type $x0 $y0 $x1 $f $s ($by0 - $s * 0.05) }

    $br = [Math]::Max(1.5, $s * 0.08)
    if ($Size -ge 40) {
        # Ombre portee legere sous le badge.
        $sh = New-RoundedPath -X $bx0 -Y ($by0 + $s * 0.025) -W ($bx1 - $bx0) -H ($by1 - $by0) -R $br
        $sb = New-Object System.Drawing.SolidBrush([System.Drawing.Color]::FromArgb(45, 0, 0, 0))
        $g.FillPath($sb, $sh); $sb.Dispose(); $sh.Dispose()
    }
    $badge = New-RoundedPath -X $bx0 -Y $by0 -W ($bx1 - $bx0) -H ($by1 - $by0) -R $br
    $brect = New-Object System.Drawing.RectangleF($bx0, ($by0 - 1), ($bx1 - $bx0), ($by1 - $by0 + 2))
    $bb = New-Object System.Drawing.Drawing2D.LinearGradientBrush($brect, (Get-Color $Type.Haut), (Get-Color $Type.Bas), 90.0)
    $g.FillPath($bb, $badge); $bb.Dispose(); $badge.Dispose()

    # Pictogramme, avec une marge proportionnee au badge.
    $bw = $bx1 - $bx0; $bh = $by1 - $by0
    $px = [Math]::Max(2.0, $bw * 0.17); $py = [Math]::Max(1.5, $bh * 0.2)
    Draw-Glyph $g $Type ($bx0 + $px) ($by0 + $py) ($bw - 2 * $px) ($bh - 2 * $py) $Size

    $g.Dispose()
    return $bmp
}

$planche = @()
foreach ($t in $types) {
    $images = @()
    foreach ($size in $typeSizes) {
        $bmp = New-TypeBitmap -Type $t -Size $size
        $images += Get-IconImage -Bitmap $bmp -Size $size
        if ($Apercu) { $planche += [pscustomobject]@{ Type = $t.Id; Size = $size; Bmp = $bmp } } else { $bmp.Dispose() }
    }
    Write-IcoFile -Path (Join-Path $OutputDir ('type_{0}.ico' -f $t.Id)) -Images $images
}

# Planche d'apercu : une ligne par type, toutes les tailles, sur fond clair
# et sur fond sombre.
if ($Apercu) {
    if (-not (Test-Path $Apercu)) { New-Item -ItemType Directory -Path $Apercu -Force | Out-Null }
    $cell = 272; $w = $cell * ($typeSizes.Count) + 20; $h = ($cell / 2) * $types.Count * 2
    $sheet = New-Object System.Drawing.Bitmap([int]$w, [int]$h)
    $g = [System.Drawing.Graphics]::FromImage($sheet)
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::NearestNeighbor
    $g.Clear((Get-Color '#F3F4F6'))
    $dark = New-Object System.Drawing.SolidBrush((Get-Color '#1B1D22'))
    $g.FillRectangle($dark, 0, ($h / 2), $w, ($h / 2)); $dark.Dispose()
    foreach ($fond in 0, 1) {
        $row = 0
        foreach ($t in $types) {
            $x = 10
            foreach ($size in $typeSizes) {
                $item = $planche | Where-Object { $_.Type -eq $t.Id -and $_.Size -eq $size }
                $y = $fond * ($h / 2) + $row * ($cell / 2) + 4
                if ($size -le 64) {
                    # Petites tailles : a l'echelle 1 puis agrandies x2.
                    $g.DrawImage($item.Bmp, $x, $y, $size, $size)
                    $g.DrawImage($item.Bmp, ($x + $size + 6), $y, ($size * 2), ($size * 2))
                } else {
                    $g.DrawImage($item.Bmp, $x, $y, 128, 128)
                }
                $x += [Math]::Max(80, $size * 3 + 16)
            }
            $row++
        }
    }
    $g.Dispose()
    $out = Join-Path $Apercu 'apercu_icones_types.png'
    $sheet.Save($out, [System.Drawing.Imaging.ImageFormat]::Png)
    $sheet.Dispose()
    foreach ($p in $planche) { $p.Bmp.Dispose() }
    Write-Host ("  [OK] {0}" -f $out)
}

Write-Host ''
Write-Host 'Icones generees.'
