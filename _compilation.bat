@echo off
rem ===========================================================================
rem  ProcWatch - Compilation en 1 clic
rem ---------------------------------------------------------------------------
rem  Verifie les outils necessaires, explique comment installer ce qui manque,
rem  puis produit build\ProcWatch.exe (binaire autonome, sans console).
rem
rem  Options :
rem     /notest    ignore les tests unitaires
rem     /res       force la regeneration des ressources Windows (icone+manifeste)
rem     /clean     supprime les fichiers generes avant de compiler
rem     /run       lance l'application a la fin de la compilation
rem     /nopause   ne marque pas de pause finale (usage en integration continue)
rem ===========================================================================

setlocal EnableExtensions EnableDelayedExpansion
title Compilation de ProcWatch

set "ROOT=%~dp0"
set "SRC=%ROOT%src"
set "OUT=%ROOT%build"
set "EXE=%OUT%\ProcWatch.exe"
set "MANIFEST=%SRC%\app.manifest"
set "ICON=%SRC%\assets\icon.ico"
rem Icones compilees, dans cet ordre : l'application (rang 0), puis les types
rem de fichiers des visionneuses (rangs 1 a 4, voir src\assets\assets.go).
set "ICONS=%ICON%,%SRC%\assets\type_md.ico,%SRC%\assets\type_json.ico,%SRC%\assets\type_txt.ico,%SRC%\assets\type_nfo.ico"
set "SYSO=%SRC%\cmd\procwatch\rsrc.syso"
set "MODULE=procwatch"
set "VERSION=1.0.0"
set "RSRC=github.com/akavel/rsrc@v0.10.2"
set "GOMIN_MAJOR=1"
set "GOMIN_MINOR=21"

set "SKIPTESTS="
set "FORCERES="
set "DOCLEAN="
set "DORUN="
set "NOPAUSE="
for %%A in (%*) do (
    if /I "%%~A"=="/notest"  set "SKIPTESTS=1"
    if /I "%%~A"=="/res"     set "FORCERES=1"
    if /I "%%~A"=="/clean"   set "DOCLEAN=1"
    if /I "%%~A"=="/run"     set "DORUN=1"
    if /I "%%~A"=="/nopause" set "NOPAUSE=1"
)

echo.
echo  ===========================================================
echo    ProcWatch %VERSION%  -  compilation de l'executable
echo  ===========================================================
echo.

if not exist "%SRC%\go.mod" goto :err_layout

rem ---------------------------------------------------------------------------
:etape1
echo  [1/6] Verification de Go...
where go >nul 2>&1
if errorlevel 1 goto :err_nogo

set "GOVER="
for /f "tokens=3" %%v in ('go version 2^>nul') do set "GOVER=%%v"
if not defined GOVER goto :err_nogo

set "GOVERNUM=%GOVER:go=%"
for /f "tokens=1,2 delims=." %%a in ("%GOVERNUM%") do (
    set "GOMAJ=%%a"
    set "GOMIN=%%b"
)
if not defined GOMAJ goto :err_nogo
if not defined GOMIN set "GOMIN=0"

if %GOMAJ% LSS %GOMIN_MAJOR% goto :err_oldgo
if %GOMAJ% EQU %GOMIN_MAJOR% if %GOMIN% LSS %GOMIN_MINOR% goto :err_oldgo

echo        OK - %GOVER%
echo.

rem ---------------------------------------------------------------------------
:etape2
echo  [2/6] Verification de Git...
where git >nul 2>&1
if errorlevel 1 goto :err_nogit
for /f "tokens=3" %%v in ('git --version 2^>nul') do set "GITVER=%%v"
echo        OK - git %GITVER%
echo.

if defined DOCLEAN (
    echo        Nettoyage des fichiers generes...
    if exist "%SYSO%" del /q "%SYSO%" >nul 2>&1
    if exist "%OUT%"  rmdir /s /q "%OUT%" >nul 2>&1
)

rem ---------------------------------------------------------------------------
:etape3
echo  [3/6] Resolution des dependances Go...
pushd "%SRC%"
if not exist "%SRC%\go.sum" (
    echo        Premiere compilation : telechargement des modules ^(connexion Internet requise^)...
    go mod tidy
    if errorlevel 1 (
        popd
        goto :err_deps
    )
) else (
    go mod download
    if errorlevel 1 (
        popd
        goto :err_deps
    )
)
popd
echo        OK
echo.

rem ---------------------------------------------------------------------------
:etape4
echo  [4/6] Ressources Windows ^(icone + manifeste^)...
if defined FORCERES if exist "%SYSO%" del /q "%SYSO%" >nul 2>&1

rem Une icone plus recente que rsrc.syso le rend perime : regeneration.
if exist "%SYSO%" (
    powershell -NoProfile -Command "if (Get-ChildItem '%SRC%\assets\*.ico' | Where-Object { $_.LastWriteTime -gt (Get-Item '%SYSO%').LastWriteTime }) { exit 1 }" >nul 2>&1
    if errorlevel 1 (
        echo        Icones modifiees : regeneration de rsrc.syso
        del /q "%SYSO%" >nul 2>&1
    )
)

if exist "%SYSO%" (
    echo        OK - deja present ^(utilisez /res pour regenerer^)
    echo.
    goto :etape5
)

if not exist "%MANIFEST%" goto :err_manifest
for %%I in ("%ICONS:,=" "%") do if not exist "%%~I" (
    set "ICON=%%~I"
    goto :err_icon
)

echo        Generation de rsrc.syso via %RSRC% ...
pushd "%SRC%"
go run %RSRC% -manifest "%MANIFEST%" -ico "%ICONS%" -arch amd64 -o "%SYSO%"
if errorlevel 1 (
    echo        Echec ; nouvelle tentative avec la derniere version de rsrc...
    go run github.com/akavel/rsrc@latest -manifest "%MANIFEST%" -ico "%ICONS%" -arch amd64 -o "%SYSO%"
    if errorlevel 1 (
        popd
        goto :err_rsrc
    )
)
popd
if not exist "%SYSO%" goto :err_rsrc
echo        OK
echo.

rem ---------------------------------------------------------------------------
:etape5
echo  [5/6] Tests unitaires...
if defined SKIPTESTS (
    echo        Ignores ^(option /notest^)
    echo.
    goto :etape6
)
pushd "%SRC%"
go test ./...
if errorlevel 1 (
    popd
    goto :err_tests
)
popd
echo        OK
echo.

rem ---------------------------------------------------------------------------
:etape6
echo  [6/6] Compilation de l'executable...
if not exist "%OUT%" mkdir "%OUT%"

set "COMMIT="
for /f "tokens=*" %%h in ('git -C "%ROOT%." rev-parse --short HEAD 2^>nul') do set "COMMIT=%%h"

set "LDFLAGS=-H windowsgui -s -w -X %MODULE%/internal/appinfo.Version=%VERSION%"
if defined COMMIT set "LDFLAGS=%LDFLAGS% -X %MODULE%/internal/appinfo.Commit=%COMMIT%"

pushd "%SRC%"
set "CGO_ENABLED=0"
set "GOOS=windows"
set "GOARCH=amd64"
go build -trimpath -ldflags="%LDFLAGS%" -o "%EXE%" .\cmd\procwatch
if errorlevel 1 (
    popd
    goto :err_build
)
popd

if not exist "%EXE%" goto :err_build

if not exist "%OUT%\config.json" (
    if exist "%ROOT%config.example.json" (
        copy /y "%ROOT%config.example.json" "%OUT%\config.json" >nul
        echo        Configuration d'exemple copiee dans build\config.json
    )
)

echo        OK
echo.
echo  ===========================================================
echo    COMPILATION REUSSIE
echo  ===========================================================
echo.
echo    Executable : %EXE%
for %%F in ("%EXE%") do echo    Taille     : %%~zF octets
echo    Version    : %VERSION% %COMMIT%
echo.
echo    L'application se lance en arriere-plan : son icone apparait
echo    dans la zone de notification, a cote de l'horloge.
echo    La configuration est lue dans config.json, place a cote de
echo    l'executable.
echo.

if defined DORUN (
    echo    Lancement de ProcWatch...
    start "" "%EXE%"
)
goto :fin

rem ===========================================================================
rem  Diagnostics
rem ===========================================================================

:err_layout
echo  ERREUR : le dossier "src" est introuvable ou incomplet.
echo.
echo    Ce script doit rester a la racine du projet, a cote du dossier src\ :
echo.
echo       %ROOT%
echo         +-- _compilation.bat   ^(ce fichier^)
echo         +-- src\go.mod
echo.
goto :echec

:err_nogo
echo        MANQUANT
echo.
echo  ---------------------------------------------------------------
echo   Go n'est pas installe ^(ou pas accessible depuis le PATH^).
echo  ---------------------------------------------------------------
echo.
echo   Solution 1 - avec le gestionnaire de paquets Windows :
echo.
echo       winget install --id GoLang.Go -e
echo.
echo   Solution 2 - installation manuelle :
echo.
echo       1. Ouvrir https://go.dev/dl/
echo       2. Telecharger "go1.xx.x.windows-amd64.msi"
echo       3. Executer le programme d'installation ^(tout par defaut^)
echo.
echo   IMPORTANT : fermez puis rouvrez cette fenetre apres installation,
echo   pour que le PATH soit pris en compte, puis relancez ce script.
echo.
goto :echec

:err_oldgo
echo        VERSION TROP ANCIENNE
echo.
echo  ---------------------------------------------------------------
echo   Go %GOVER% est installe ; la version %GOMIN_MAJOR%.%GOMIN_MINOR% ou superieure est requise.
echo  ---------------------------------------------------------------
echo.
echo   Mise a jour :
echo.
echo       winget upgrade --id GoLang.Go -e
echo.
echo   ou telecharger la derniere version sur https://go.dev/dl/
echo.
goto :echec

:err_nogit
echo        MANQUANT
echo.
echo  ---------------------------------------------------------------
echo   Git n'est pas installe. Go l'utilise pour telecharger les
echo   dependances du projet ^(walk, gopsutil, x/sys^).
echo  ---------------------------------------------------------------
echo.
echo   Solution 1 - avec le gestionnaire de paquets Windows :
echo.
echo       winget install --id Git.Git -e
echo.
echo   Solution 2 - installation manuelle :
echo.
echo       1. Ouvrir https://git-scm.com/download/win
echo       2. Telecharger et executer l'installeur ^(tout par defaut^)
echo.
echo   Fermez puis rouvrez cette fenetre apres installation.
echo.
goto :echec

:err_deps
echo.
echo  ---------------------------------------------------------------
echo   ERREUR : le telechargement des dependances a echoue.
echo  ---------------------------------------------------------------
echo.
echo   Causes les plus frequentes :
echo.
echo     1. Pas de connexion Internet.
echo        Le premier build doit telecharger les modules ; les suivants
echo        fonctionnent hors ligne ^(cache dans %%USERPROFILE%%\go\pkg\mod^).
echo.
echo     2. Proxy d'entreprise. Configurez-le puis relancez :
echo.
echo           setx HTTP_PROXY  http://proxy.entreprise.local:8080
echo           setx HTTPS_PROXY http://proxy.entreprise.local:8080
echo.
echo     3. Acces au proxy Go bloque. Essayez :
echo.
echo           go env -w GOPROXY=direct
echo.
goto :echec

:err_manifest
echo  ERREUR : fichier manquant : %MANIFEST%
echo.
echo   Ce manifeste est indispensable : sans lui, la bibliotheque
echo   graphique walk refuse de demarrer ^(Common Controls 6^).
echo.
goto :echec

:err_icon
echo  ERREUR : fichier manquant : %ICON%
echo.
echo   Regenerez les icones avec :
echo.
echo       powershell -ExecutionPolicy Bypass -File "%ROOT%tools\make_icon.ps1"
echo.
goto :echec

:err_rsrc
echo.
echo  ---------------------------------------------------------------
echo   ERREUR : generation des ressources Windows impossible.
echo  ---------------------------------------------------------------
echo.
echo   L'outil rsrc integre l'icone et le manifeste dans l'executable.
echo   Il est telecharge automatiquement par Go au premier usage.
echo.
echo   Installation manuelle puis nouvelle tentative :
echo.
echo       go install github.com/akavel/rsrc@latest
echo       "%%USERPROFILE%%\go\bin\rsrc.exe" -manifest "%MANIFEST%" -ico "%ICONS%" -arch amd64 -o "%SYSO%"
echo.
goto :echec

:err_tests
echo.
echo  ---------------------------------------------------------------
echo   ERREUR : des tests unitaires ont echoue.
echo  ---------------------------------------------------------------
echo.
echo   Le detail figure ci-dessus. Pour compiler malgre tout :
echo.
echo       _compilation.bat /notest
echo.
goto :echec

:err_build
echo.
echo  ---------------------------------------------------------------
echo   ERREUR : la compilation a echoue.
echo  ---------------------------------------------------------------
echo.
echo   Le message du compilateur figure ci-dessus.
echo   Pour repartir d'un etat propre :
echo.
echo       _compilation.bat /clean
echo.
goto :echec

:echec
echo.
echo  ===========================================================
echo    COMPILATION INTERROMPUE
echo  ===========================================================
echo.
if not defined NOPAUSE pause
endlocal
exit /b 1

:fin
if not defined NOPAUSE pause
endlocal
exit /b 0
