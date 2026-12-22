using System;
using System.Drawing;
using System.Windows.Forms;
using System.Runtime.InteropServices;
using System.Text;
using System.Text.RegularExpressions;
using System.IO;

internal static class SshAskPass
{
    private static void WriteAnswer(string answer)
    {
        using (var output = new StreamWriter(Console.OpenStandardOutput(), new UTF8Encoding(false)))
            output.WriteLine(answer);
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct Credential
    {
        public uint Flags, Type;
        public IntPtr Target, Comment;
        public System.Runtime.InteropServices.ComTypes.FILETIME Written;
        public uint Size;
        public IntPtr Blob;
    }

    [DllImport("advapi32.dll", CharSet = CharSet.Unicode)]
    private static extern bool CredRead(string name, uint type, uint flags, out IntPtr ptr);
    [DllImport("advapi32.dll")]
    private static extern void CredFree(IntPtr ptr);

    private static int Confirm()
    {
        string message = new StreamReader(Console.OpenStandardInput(), Encoding.UTF8).ReadToEnd();
        using (var form = new Form { Text = "本次远程执行确认", ClientSize = new Size(760, 510),
                                     StartPosition = FormStartPosition.CenterScreen, TopMost = true })
        {
            var content = new TextBox { Multiline = true, ReadOnly = true, WordWrap = false,
                ScrollBars = ScrollBars.Both, MaxLength = 0, Text = message,
                Anchor = AnchorStyles.Left | AnchorStyles.Right | AnchorStyles.Top | AnchorStyles.Bottom };
            content.SetBounds(12, 12, 736, 438);
            var ok = new Button { Text = "执行一次", DialogResult = DialogResult.OK };
            var no = new Button { Text = "拒绝", DialogResult = DialogResult.Cancel };
            ok.Anchor = no.Anchor = AnchorStyles.Bottom | AnchorStyles.Right;
            ok.SetBounds(530, 465, 100, 32);
            no.SetBounds(645, 465, 100, 32);
            form.Controls.AddRange(new Control[] { no, ok, content });
            form.CancelButton = no;
            return form.ShowDialog() == DialogResult.OK && content.Text == message ? 0 : 1;
        }
    }

    [STAThread]
    private static int Main(string[] args)
    {
        Application.EnableVisualStyles();
        string target = Environment.GetEnvironmentVariable("JSA_TARGET");
        if (String.IsNullOrEmpty(target) && args.Length == 1 && args[0] == "--confirm")
            return Serialized(Confirm);
        if (!String.IsNullOrEmpty(target))
        {
            if (File.Exists(Environment.GetEnvironmentVariable("JSA_CANCEL"))) return 1;
            if (args.Length == 1 && Regex.IsMatch(args[0],
                @"\A(?:\([^()\r\n]+@[^()\r\n]+\) |[^\s]+@[^\s]+'s )?password:[ \t]*\z",
                RegexOptions.IgnoreCase | RegexOptions.CultureInvariant))
            {
                IntPtr ptr;
                if (!CredRead(target, 1, 0, out ptr)) return 1;
                try
                {
                    var cred = (Credential)Marshal.PtrToStructure(ptr, typeof(Credential));
                    WriteAnswer(Marshal.PtrToStringUni(cred.Blob, (int)cred.Size / 2));
                    return 0;
                }
                finally { CredFree(ptr); }
            }
        }
        return Serialized(Prompt);
    }

    private static int Serialized(Func<int> show)
    {
        using (var mutex = new System.Threading.Mutex(false, @"Local\JumpServerAgent.Dialog"))
        {
            try { if (!mutex.WaitOne(110000)) return 1; }
            catch (System.Threading.AbandonedMutexException) { }
            try { return show(); }
            finally { mutex.ReleaseMutex(); }
        }
    }

    private static int Prompt()
    {
        string[] args = Environment.GetCommandLineArgs();
        using (var form = new Form())
        using (var prompt = new Label())
        using (var input = new TextBox())
        using (var ok = new Button())
        using (var cancel = new Button())
        using (var timer = new Timer())
        {
            form.Text = "JumpServer SSH 认证 " + Environment.GetEnvironmentVariable("JSA_ALIAS");
            form.ClientSize = new Size(640, 230);
            form.StartPosition = FormStartPosition.CenterScreen;
            form.FormBorderStyle = FormBorderStyle.FixedDialog;
            form.MaximizeBox = false;
            form.MinimizeBox = false;
            form.TopMost = true;
            prompt.Text = "请输入密码或最新 OTP。输入值仅通过管道交给 OpenSSH，不保存。\n\n"
                + (args.Length > 1 ? args[1] : "Authentication:");
            prompt.SetBounds(18, 16, 604, 100);
            input.UseSystemPasswordChar = true;
            input.SetBounds(18, 125, 604, 28);
            ok.Text = "确认";
            ok.SetBounds(422, 185, 95, 30);
            ok.DialogResult = DialogResult.OK;
            cancel.Text = "取消";
            cancel.SetBounds(527, 185, 95, 30);
            cancel.DialogResult = DialogResult.Cancel;
            form.Controls.AddRange(new Control[] { prompt, input, ok, cancel });
            form.AcceptButton = ok;
            form.CancelButton = cancel;
            form.Shown += delegate { input.Focus(); };
            string stop = Environment.GetEnvironmentVariable("JSA_CANCEL");
            if (!String.IsNullOrEmpty(stop))
            {
                timer.Interval = 250;
                timer.Tick += delegate { if (File.Exists(stop)) form.Close(); };
                timer.Start();
            }
            if (form.ShowDialog() != DialogResult.OK)
            {
                string cancelFile = Environment.GetEnvironmentVariable("JSA_CANCEL");
                if (!String.IsNullOrEmpty(cancelFile)) File.WriteAllText(cancelFile, "");
                return 1;
            }
            WriteAnswer(input.Text);
            input.Clear();
            return 0;
        }
    }
}
