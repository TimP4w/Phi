import { atomOneDark, CodeBlock } from "react-code-blocks";
import { useState } from "react";
import { observer } from "mobx-react-lite";
import { COLORS } from "../../shared/colors";
import { Button } from "@heroui/react";
import { Check, Copy, FileText, Loader2 } from "lucide-react";

type DescribeTabProps = {
  describe?: string;
  isLoading?: boolean;
};

export const DescribeTab = observer(({ describe, isLoading }: DescribeTabProps) => {
  const [copied, setCopied] = useState(false);

  const handleCopy = () => {
    navigator.clipboard.writeText(describe ?? "").then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    });
  };

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-full gap-3 text-muted py-20">
        <Loader2 className="w-5 h-5 animate-spin" />
        <span className="text-sm">Loading resource definition…</span>
      </div>
    );
  }

  if (!describe) {
    return (
      <div className="flex flex-col items-center justify-center h-full gap-2 text-muted">
        <FileText className="w-8 h-8 opacity-30" />
        <span className="text-sm">No resource definition</span>
      </div>
    );
  }

  return (
    <div className="relative h-full">
      <Button
        size="sm"
        variant="secondary"
        className="absolute top-3 right-4 z-10"
        onPress={handleCopy}
      >
        {copied ? (
          <Check className="w-3.5 h-3.5 text-success" />
        ) : (
          <Copy className="w-3.5 h-3.5" />
        )}
        {copied ? "Copied!" : "Copy"}
      </Button>
      <CodeBlock
        text={describe}
        language="yaml"
        showLineNumbers
        customStyle={{ background: COLORS.MAIN }}
        codeContainerStyle={{
          backgroundColor: COLORS.MAIN,
          padding: 0,
          margin: 0,
        }}
        lineNumberContainerStyle={{}}
        theme={atomOneDark}
      />
    </div>
  );
});
