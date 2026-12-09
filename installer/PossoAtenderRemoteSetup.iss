; =============================================================================
;  PossoAtenderRemote — instalador Windows (precisa de administrador)
;
;  Este script só mostra as telas e extrai os arquivos para uma pasta
;  temporária. Quem instala é o PossoAtenderRemoteHelper.exe (pasta helper/):
;  chama a instalação silenciosa do próprio programa e regista o ID no servidor.
;  O modo técnico é ativado depois, dentro do programa (Configurações, Geral,
;  Modo técnico), não aqui. A desinstalação é a do programa
;  ("Adicionar ou remover programas"), por isso este instalador não cria uma.
;
;  Silencioso: PossoAtenderRemoteSetup.exe /VERYSILENT
;  Compilar:   ISCC /DAppVersion=0.4.1 /DBuildDir=..\build installer\PossoAtenderRemoteSetup.iss
;  BuildDir contém: client\ (programa compilado), PossoAtenderRemoteHelper.exe, icon.ico
; =============================================================================

#define AppName   "PossoAtenderRemote"
#define HelperExe "PossoAtenderRemoteHelper.exe"
#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef BuildDir
  #define BuildDir "..\build"
#endif

[Setup]
AppId={{B3C1F0A4-5D27-4E8B-9A61-7F2E4C0D8B15}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher=PossoAtender
AppPublisherURL=https://possoatender.com
CreateAppDir=no
Uninstallable=no
DisableProgramGroupPage=yes
DisableReadyPage=yes
OutputDir=dist
OutputBaseFilename=PossoAtenderRemoteSetup-{#AppVersion}
SetupIconFile={#BuildDir}\icon.ico
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
InfoBeforeFile=aviso.txt
MinVersion=10.0
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64compatible
VersionInfoVersion={#AppVersion}
VersionInfoCompany=PossoAtender
VersionInfoDescription={#AppName} Setup
VersionInfoProductName={#AppName}

[Languages]
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Files]
; Só o programa nesta pasta: a instalação silenciosa copia a pasta inteira.
Source: "{#BuildDir}\client\*"; DestDir: "{tmp}\client"; Flags: ignoreversion recursesubdirs createallsubdirs deleteafterinstall
Source: "{#BuildDir}\{#HelperExe}"; DestDir: "{tmp}"; Flags: ignoreversion deleteafterinstall

[Run]
Filename: "{commonpf64}\{#AppName}\{#AppName}.exe"; Description: "Abrir o PossoAtenderRemote"; Flags: postinstall nowait skipifsilent runasoriginaluser; Check: InstallSucceeded

[Code]
var
  ResultFile: String;
  InstallOk: Boolean;
  ResultId, ResultMessage: String;
  ResultTechnician: Boolean;

function InstallSucceeded: Boolean;
begin
  Result := InstallOk;
end;

procedure InitializeWizard;
begin
  ResultFile := ExpandConstant('{tmp}\result.ini');
end;

{ ID em grupos de três, como o programa mostra. }
function FormatId(const Id: String): String;
var I: Integer;
begin
  Result := '';
  for I := 1 to Length(Id) do begin
    Result := Result + Id[I];
    if (I mod 3 = 0) and (I < Length(Id)) then Result := Result + ' ';
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var ResultCode: Integer; Params: String;
begin
  if CurStep <> ssPostInstall then Exit;

  WizardForm.StatusLabel.Caption := 'Instalando o PossoAtenderRemote (pode levar de 1 a 3 minutos)...';
  WizardForm.FilenameLabel.Caption := '';
  DeleteFile(ResultFile);

  Params := 'install --source "' + ExpandConstant('{tmp}\client') + '" --result "' + ResultFile + '"';

  InstallOk := Exec(ExpandConstant('{tmp}\{#HelperExe}'), Params, '', SW_HIDE,
    ewWaitUntilTerminated, ResultCode) and (ResultCode = 0);

  ResultId := GetIniString('result', 'id', '', ResultFile);
  ResultMessage := GetIniString('result', 'message', '', ResultFile);
  ResultTechnician := GetIniString('result', 'technician', '0', ResultFile) = '1';

  if (not InstallOk) and (not WizardSilent) then begin
    if ResultMessage = '' then
      ResultMessage := 'Não foi possível instalar o PossoAtenderRemote. Fale com o seu suporte.';
    MsgBox(ResultMessage, mbError, MB_OK);
  end;
end;

procedure CurPageChanged(CurPageID: Integer);
var Text: String;
begin
  if CurPageID <> wpFinished then Exit;

  if not InstallOk then begin
    WizardForm.FinishedHeadingLabel.Caption := 'A instalação não foi concluída';
    WizardForm.FinishedLabel.Caption := ResultMessage + #13#10 + #13#10 +
      'O detalhe técnico está em C:\ProgramData\PossoAtenderRemote\helper.log.';
    Exit;
  end;

  { O ID não aparece aqui de propósito: quem o lê nesta tela informa o número
    antes de abrir o programa. Concluir abre o programa, que mostra o ID. }
  WizardForm.FinishedHeadingLabel.Caption := 'PossoAtenderRemote instalado';
  Text := 'Clique em Concluir: o programa abre e mostra o ID deste computador. ' +
    'Informe esse número ao seu suporte.';
  WizardForm.RunList.Visible := False;
  if ResultTechnician then
    Text := Text + #13#10 + #13#10 + 'O modo técnico continua ativo: este computador pode conectar a outros.'
  else
    Text := Text + #13#10 + #13#10 +
      'Ninguém entra sem a sua autorização: a cada acesso aparece um aviso na tela ' +
      'e você precisa clicar em Aceitar.';
  if ResultMessage <> '' then
    Text := Text + #13#10 + #13#10 + ResultMessage;
  WizardForm.FinishedLabel.Caption := Trim(Text);
end;
