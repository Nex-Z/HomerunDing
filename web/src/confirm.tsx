import { useRef } from "react";
import { Button } from "./components/ui/button";
export function Confirm({
  title,
  description,
  disabled,
  children,
  accept,
}: {
  title: string;
  description: string;
  disabled?: boolean;
  children: React.ReactNode;
  accept: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  return (
    <>
      <Button
        variant="ghost"
        className="danger"
        disabled={disabled}
        onClick={() => ref.current?.showModal()}
      >
        {children}
      </Button>
      <dialog ref={ref} aria-label={title}>
        <div className="dialogHead">
          <span className="artwork mascot" />
          <h3>{title}</h3>
        </div>
        <p>{description}</p>
        <div className="filters">
          <Button variant="outline" onClick={() => ref.current?.close()}>
            取消
          </Button>
          <Button
            disabled={disabled}
            onClick={() => {
              ref.current?.close();
              accept();
            }}
          >
            {title}
          </Button>
        </div>
      </dialog>
    </>
  );
}
