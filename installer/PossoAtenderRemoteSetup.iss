; =============================================================================
;  PossoAtenderRemote — instalador Windows (precisa de administrador)
;
;  Este script só mostra as telas e extrai os arquivos para uma pasta
;  temporária. Quem instala é o PossoAtenderRemoteHelper.exe (pasta helper/):
;  chama a instalação silenciosa do próprio programa, regista o ID no servidor
;  e, com chave, ativa o modo técnico. A desinstalação é a do programa
;  ("Adicionar ou remover programas"), por isso este instalador não cria uma.
;
;  Silencioso: PossoAtenderRemoteSetup.exe /VERYSILENT [/KEY=ABCD-EFGH]
;  Compilar:   ISCC /DAppVersion=0.2.0 /DBuildDir=..\build installer\PossoAtenderRemoteSetup.iss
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
  KeyPage: TInputQueryWizardPage;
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
  KeyPage := CreateInputQueryPage(
    wpInfoBefore,
    'Você é do suporte técnico?',
    'Se você é cliente, deixe em branco e clique em Avançar.',
    'Só quem presta suporte precisa de chave: ela libera a conexão a outros computadores. ' +
    'A chave é gerada no painel do PossoAtender (Máquinas remotas, Meu computador), ' +
    'vale 30 minutos e serve uma única vez.'
  );
  KeyPage.Add('Chave de técnico (opcional):', False);
  KeyPage.Values[0] := ExpandConstant('{param:KEY|}');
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
var ResultCode: Integer; Params, Key: String;
begin
  if CurStep <> ssPostInstall then Exit;

  WizardForm.StatusLabel.Caption := 'Instalando o PossoAtenderRemote (pode levar de 1 a 3 minutos)...';
  WizardForm.FilenameLabel.Caption := '';
  DeleteFile(ResultFile);

  Params := 'install --source "' + ExpandConstant('{tmp}\client') + '" --result "' + ResultFile + '"';
  Key := Trim(KeyPage.Values[0]);
  if Key <> '' then Params := Params + ' --key "' + Key + '"';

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

  if ResultId <> '' then begin
    WizardForm.FinishedHeadingLabel.Caption := 'ID deste computador:' + #13#10 + FormatId(ResultId);
    Text := 'Informe este número ao seu suporte.';
  end else begin
    WizardForm.FinishedHeadingLabel.Caption := 'PossoAtenderRemote instalado';
    Text := '';
  end;
  if ResultTechnician then
    Text := Text + #13#10 + #13#10 + 'Modo técnico ativado: este computador pode conectar a outros.'
  else
    Text := Text + #13#10 + #13#10 +
      'Ninguém entra sem a sua autorização: a cada acesso aparece um aviso na tela ' +
      'e você precisa clicar em Aceitar.';
  if ResultMessage <> '' then
    Text := Text + #13#10 + #13#10 + ResultMessage;
  WizardForm.FinishedLabel.Caption := Trim(Text);
end;
