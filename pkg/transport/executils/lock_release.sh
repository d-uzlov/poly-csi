my_id=$1
file=$2

lock_version=poly_csi_lock_2
read -r header l_id l_start l_end < "$file" || true

if [ "$header" = "" ]; then
	exit 30
elif [ "$header" = "$lock_version" ]; then
	if [ "$l_id" = "" -o "$l_start" = "" -o "$l_end" = "" ]; then
		exit 20
	fi
	if [ ! "$l_id" = "$my_id" ]; then
		exit 22
	fi
else
	exit 31
fi

: > "$file"
